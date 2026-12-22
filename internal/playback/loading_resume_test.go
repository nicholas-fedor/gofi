// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package playback

import (
	"context"
	"sync"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/internal/playback/queue"
)

// fakeResumer resumes each ref in its map at the position mapped to it, and counts the lookups by
// ref.
type fakeResumer struct {
	// at holds where each ref resumes. Refs it does not hold do not resume.
	at map[string]time.Duration
	// asked counts the lookups by ref.
	asked map[string]int
	// gate, when set, makes each lookup wait until it is closed or the open is abandoned.
	gate chan struct{}
	// starts, when set, receives the ref of each lookup as it starts.
	starts chan string
	mu     sync.Mutex
}

// resumingKind is a kind of opener an item that resumes can come from.
type resumingKind struct {
	// open returns the opener and the fake behind it for tracks of the lengths passed in.
	open func(frames map[string]int) (Opener, *fakeOpener)
	// name names the kind.
	name string
}

// ResumeAt returns where the ref resumes, after the gate when there is one.
//
// Parameters:
//   - ctx: ends the wait at the gate.
//   - item: the item.
//
// Returns:
//   - time.Duration: the position.
//   - bool: false when the ref does not resume.
func (f *fakeResumer) ResumeAt(ctx context.Context, item *queue.Item) (time.Duration, bool) {
	f.mu.Lock()
	gate, starts := f.gate, f.starts

	if f.asked == nil {
		f.asked = map[string]int{}
	}

	f.asked[item.Ref]++
	f.mu.Unlock()

	if starts != nil {
		starts <- item.Ref
	}

	if gate != nil {
		select {
		case <-gate:
		case <-ctx.Done():
			return 0, false
		}
	}

	f.mu.Lock()
	defer f.mu.Unlock()

	at, ok := f.at[item.Ref]

	return at, ok
}

// TestResumeCountsJump covers an entry that opens where its item resumes after the state showed it
// at its start, which counts as a move other than playing, from either kind of source.
func TestResumeCountsJump(t *testing.T) {
	t.Parallel()

	for _, kind := range resumingKinds() {
		t.Run(kind.name, func(t *testing.T) {
			t.Parallel()

			h, _ := newResuming(t, kind, map[string]int{"a": 5000, "b": 5000})
			require.NoError(t, h.c.Play(t.Context(), items("b"), 0))

			st := h.settle(t)
			assert.Equal(t, 2*time.Second, st.Position)
			assert.Equal(t, uint64(1), st.Seeks)
		})
	}
}

// TestStartsWhereItemResumes covers each way an entry starts without an offset of its own, which is
// where its item resumes, for a local file and a server's stream alike.
func TestStartsWhereItemResumes(t *testing.T) {
	t.Parallel()

	// tests lists each way to start b, once a plays with b after it.
	tests := []struct {
		act  func(t *testing.T, h *harness) error
		name string
	}{
		{
			name: "play",
			act: func(t *testing.T, h *harness) error {
				t.Helper()

				return h.c.Play(t.Context(), items("b", "a"), 0)
			},
		},
		{
			name: "jump",
			act: func(t *testing.T, h *harness) error {
				t.Helper()

				st := h.settle(t)

				return h.c.Jump(t.Context(), st.Queue[1].ID)
			},
		},
		{
			name: "next",
			act: func(t *testing.T, h *harness) error {
				t.Helper()

				return h.c.Next(t.Context())
			},
		},
		{
			name: "prev",
			act: func(t *testing.T, h *harness) error {
				t.Helper()

				require.NoError(t, h.c.Play(t.Context(), items("b", "a"), 1))
				h.settle(t)

				return h.c.Prev(t.Context())
			},
		},
		{
			name: "remove the current entry",
			act: func(t *testing.T, h *harness) error {
				t.Helper()

				st := h.settle(t)

				return h.c.Remove(t.Context(), st.Current)
			},
		},
		{
			name: "resume after a stop",
			act: func(t *testing.T, h *harness) error {
				t.Helper()

				require.NoError(t, h.c.Play(t.Context(), items("b"), 0))
				h.play(t, 100)
				require.NoError(t, h.c.Stop(t.Context()))
				h.settle(t)

				return h.c.Resume(t.Context())
			},
		},
	}

	for _, kind := range resumingKinds() {
		for _, tt := range tests {
			t.Run(kind.name+" "+tt.name, func(t *testing.T) {
				t.Parallel()

				h, _ := newResuming(t, kind, map[string]int{"a": 5000, "b": 5000})
				require.NoError(t, h.c.Play(t.Context(), items("a", "b"), 0))
				require.NoError(t, tt.act(t, h))

				assertStartsAt(t, h, "b", 2*time.Second)
			})
		}
	}
}

// TestRestartsFromStart covers the starts that ignore where an item resumes.
//
// Pressing p past the first few seconds restarts the entry. It does so even while the engine has
// moved on to the next track and only the entry's tail is heard. Repeat plays an entry again from
// its start once it was heard to its end.
func TestRestartsFromStart(t *testing.T) {
	t.Parallel()

	for _, kind := range resumingKinds() {
		t.Run(kind.name+" p past the first seconds", func(t *testing.T) {
			t.Parallel()

			h, _ := newResuming(t, kind, map[string]int{"a": 1000, "b": 10000})
			require.NoError(t, h.c.Play(t.Context(), items("b"), 0))
			require.Equal(t, 2*time.Second, h.settle(t).Position)

			h.play(t, 2000)
			require.NoError(t, h.c.Prev(t.Context()))
			h.reopened(t)

			assertStartsAt(t, h, "b", 0)
		})

		t.Run(kind.name+" repeat one", func(t *testing.T) {
			t.Parallel()

			h, resumer := newResuming(t, kind, map[string]int{"b": 3000})
			require.NoError(t, h.c.SetRepeat(t.Context(), queue.RepeatOne))
			require.NoError(t, h.c.Play(t.Context(), items("b"), 0))
			require.Equal(t, 2*time.Second, h.settle(t).Position)

			out := h.sink.Advance(1100)
			require.Len(t, out, 1100)
			assert.InDelta(t, 2999, out[999][0], 0)
			assert.InDelta(t, 0, out[1000][0], 0, "b plays again from its start")

			st := h.settle(t)
			assert.Equal(t, 100*time.Millisecond, st.Position)
			assert.Equal(t, 1, resumer.lookups("b"), "only the first start asks where b resumes")
		})
	}

	t.Run("p in the tail of a track the engine finished", func(t *testing.T) {
		t.Parallel()

		resumer := &fakeResumer{}
		fake := &fakeOpener{frames: map[string]int{"a": 3100, "b": 1000}}
		h := newHarnessWith(t, fake, fake, resumer)

		require.NoError(t, h.c.Play(t.Context(), items("a", "b"), 0))

		st := h.play(t, 3070)
		require.Equal(t, "a", current(&st), "a's tail is heard")
		require.Equal(t, 1, h.loadedTracks(t), "the engine decodes b")

		resumer.set("a", time.Second)
		require.NoError(t, h.c.Prev(t.Context()))

		assertStartsAt(t, h, "a", 0)
		assert.Equal(t, 1, resumer.lookups("a"), "the restart does not ask where a resumes")
	})
}

// TestSlowResumer covers a resume point that takes long to look up:
//   - the lookup runs off the controller goroutine, and each command returns meanwhile with the
//     entry current and loading.
//   - a pause made meanwhile holds once it opens.
//   - a seek made meanwhile sets where the entry starts, in place of where its item resumes.
//   - an open abandoned during the lookup opens nothing.
func TestSlowResumer(t *testing.T) {
	t.Parallel()

	// newHeld starts a harness whose lookups wait for the returned gate.
	newHeld := func(t *testing.T) (*harness, *fakeResumer) {
		t.Helper()

		fake := &fakeOpener{frames: map[string]int{"a": 5000, "b": 5000}}
		resumer := &fakeResumer{
			at: map[string]time.Duration{"b": 2 * time.Second}, gate: make(chan struct{}), starts: make(chan string, 8),
		}

		return newHarnessWith(t, fake, fake, resumer), resumer
	}

	t.Run("commands answer", func(t *testing.T) {
		t.Parallel()

		h, resumer := newHeld(t)
		require.NoError(t, h.c.Play(t.Context(), items("b"), 0))
		assert.Equal(t, "b", <-resumer.starts)

		ctx, cancel := context.WithTimeout(t.Context(), atOnce)
		defer cancel()

		st, err := h.c.State(ctx)
		require.NoError(t, err)
		assert.True(t, st.Loading)
		assert.Equal(t, "b", current(&st))
		assert.Zero(t, st.Position)

		require.NoError(t, h.c.SetVolume(ctx, 1))
		require.NoError(t, h.c.Pause(ctx))

		close(resumer.gate)

		st = h.settle(t)
		assert.Equal(t, StatusPaused, st.Status)
		assert.Equal(t, 2*time.Second, st.Position)
	})

	t.Run("a seek wins", func(t *testing.T) {
		t.Parallel()

		h, resumer := newHeld(t)
		require.NoError(t, h.c.Play(t.Context(), items("b"), 0))
		<-resumer.starts

		require.NoError(t, h.c.Seek(t.Context(), 3*time.Second))
		close(resumer.gate)

		assertStartsAt(t, h, "b", 3*time.Second)
	})

	t.Run("an abandoned open opens nothing", func(t *testing.T) {
		t.Parallel()

		h, resumer := newHeld(t)
		require.NoError(t, h.c.Play(t.Context(), items("b", "a"), 0))
		<-resumer.starts

		require.NoError(t, h.c.Next(t.Context()))
		<-resumer.starts
		close(resumer.gate)

		assertStartsAt(t, h, "a", 0)
		assert.Zero(t, h.opener.tries("b"), "b was never opened")
	})
}

// set makes a ref resume at a position.
//
// Parameters:
//   - ref: the track's ref.
//   - at: the position.
func (f *fakeResumer) set(ref string, at time.Duration) {
	f.mu.Lock()
	defer f.mu.Unlock()

	if f.at == nil {
		f.at = map[string]time.Duration{}
	}

	f.at[ref] = at
}

// lookups returns how many times where ref resumes was asked.
//
// Parameters:
//   - ref: the track's ref.
//
// Returns:
//   - int: the count.
func (f *fakeResumer) lookups(ref string) int {
	f.mu.Lock()
	defer f.mu.Unlock()

	return f.asked[ref]
}

// resumingKinds lists the kinds of opener an item that resumes can come from. A local file seeks in
// place, and a server's stream opens partway through.
//
// Returns:
//   - []resumingKind: the kinds.
func resumingKinds() []resumingKind {
	return []resumingKind{
		{
			name: "local",
			open: func(frames map[string]int) (Opener, *fakeOpener) {
				fake := &fakeOpener{frames: frames}

				return fake, fake
			},
		},
		{
			name: "remote",
			open: func(frames map[string]int) (Opener, *fakeOpener) {
				remote := newRemote(frames)
				remote.started = make(chan time.Duration, 64)

				return remote, remote.fakeOpener
			},
		},
	}
}

// newResuming starts a harness of one kind of opener that resumes b at 2 seconds.
//
// Parameters:
//   - t: the test.
//   - kind: the kind of opener.
//   - frames: the length in frames of each track, by ref.
//
// Returns:
//   - *harness: the harness.
//   - *fakeResumer: the resumer.
func newResuming(t *testing.T, kind resumingKind, frames map[string]int) (*harness, *fakeResumer) {
	t.Helper()

	resumer := &fakeResumer{at: map[string]time.Duration{"b": 2 * time.Second}}
	opener, fake := kind.open(frames)

	return newHarnessWith(t, opener, fake, resumer), resumer
}

// assertStartsAt checks that a ref is current and heard from a position. Its first frame heard
// must be the one at that position.
//
// Parameters:
//   - t: the test.
//   - h: the harness.
//   - ref: the track's ref.
//   - at: the position.
func assertStartsAt(t *testing.T, h *harness, ref string, at time.Duration) {
	t.Helper()

	st := h.settle(t)
	assert.Equal(t, ref, current(&st))
	assert.Equal(t, at, st.Position)

	out := h.sink.Advance(1)
	require.Len(t, out, 1)
	assert.InDelta(t, float64(at/time.Millisecond), out[0][0], 0, "the audio starts where the position says")
}

// reopened waits until no seek waits for its track to reopen, since the state shows the target of a
// seek before its track plays there.
//
// Parameters:
//   - t: the test.
func (h *harness) reopened(t *testing.T) {
	t.Helper()

	require.Eventually(t, func() bool {
		waiting := true

		err := h.c.view(t.Context(), func(context.Context) error {
			waiting = h.c.jobs.Reopening() != nil

			return nil
		})

		return err == nil && !waiting
	}, eventually, time.Millisecond, "the track reopened")
}
