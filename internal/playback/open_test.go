// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package playback

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/internal/audio/decode"
	"github.com/nicholas-fedor/gofi/internal/playback/queue"
)

// atOnce bounds a call that must answer while an open is under way, far below how long the
// held opens of these tests take.
const atOnce = time.Second

// holdOpens makes the opens of refs wait until release lets them go, and reports each open as
// it starts on the returned channel.
//
// Parameters:
//   - fake: the opener.
//   - refs: the refs to hold.
//
// Returns:
//   - <-chan string: the ref of each open as it starts.
func holdOpens(fake *fakeOpener, refs ...string) <-chan string {
	fake.mu.Lock()
	defer fake.mu.Unlock()

	fake.held = make(map[string]chan struct{}, len(refs))
	for _, ref := range refs {
		fake.held[ref] = make(chan struct{})
	}

	fake.starts = make(chan string, 64)

	return fake.starts
}

// release lets the held opens of ref go.
//
// Parameters:
//   - fake: the opener.
//   - ref: the held ref.
func release(fake *fakeOpener, ref string) {
	fake.mu.Lock()
	defer fake.mu.Unlock()

	close(fake.held[ref])
}

// lateOpens returns how many held opens had been abandoned by the time they were let go.
//
// Returns:
//   - int: the count.
func (f *fakeOpener) lateOpens() int {
	f.mu.Lock()
	defer f.mu.Unlock()

	return f.late
}

// await refreshes the controller, as its ticker does, until its state passes check. It fails the
// test when the state does not pass within 5 seconds. Unlike a wait that settles the controller,
// it waits for no open to end, so it works while an open is held.
//
// Parameters:
//   - t: the test.
//   - check: what the state must pass.
//
// Returns:
//   - State: the state that passed.
func (h *harness) await(t *testing.T, check func(st *State) bool) State {
	t.Helper()

	deadline := time.Now().Add(eventually)

	for {
		require.NoError(t, h.c.do(t.Context(), func(context.Context) error { return nil }))

		st, err := h.c.State(t.Context())
		require.NoError(t, err)

		if check(&st) {
			return st
		}

		require.True(t, time.Now().Before(deadline), "the state never matched, last state: %+v", st)
		time.Sleep(time.Millisecond)
	}
}

// TestCommandsAbandonOpen covers each command that changes what plays while the entry to play
// opens. Such a command abandons the open, and the decoder that comes late is closed. Clear
// keeps the current entry, so it lets the entry open.
func TestCommandsAbandonOpen(t *testing.T) {
	t.Parallel()

	// tests lists each command with the ref current once it is done, or "" for none, and
	// whether it abandons the open of a.
	tests := []struct {
		act       func(ctx context.Context, h *harness, st *State) error
		name      string
		want      string
		abandons  bool
		wantState Status
	}{
		{
			name:     "next",
			act:      func(ctx context.Context, h *harness, _ *State) error { return h.c.Next(ctx) },
			want:     "b",
			abandons: true, wantState: StatusPlaying,
		},
		{
			name:     "jump",
			act:      func(ctx context.Context, h *harness, st *State) error { return h.c.Jump(ctx, st.Queue[1].ID) },
			want:     "b",
			abandons: true, wantState: StatusPlaying,
		},
		{
			name:     "remove the opening entry",
			act:      func(ctx context.Context, h *harness, st *State) error { return h.c.Remove(ctx, st.Current) },
			want:     "b",
			abandons: true, wantState: StatusPlaying,
		},
		{
			name: "play another queue",
			act: func(ctx context.Context, h *harness, _ *State) error {
				return h.c.Play(ctx, items("b"), 0)
			},
			want:     "b",
			abandons: true, wantState: StatusPlaying,
		},
		{
			name:     "stop",
			act:      func(ctx context.Context, h *harness, _ *State) error { return h.c.Stop(ctx) },
			want:     "a",
			abandons: true, wantState: StatusStopped,
		},
		{
			name:     "clear",
			act:      func(ctx context.Context, h *harness, _ *State) error { return h.c.Clear(ctx) },
			want:     "a",
			abandons: false, wantState: StatusPlaying,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			h := newHarness(t, map[string]int{"a": 1000, "b": 1000})
			starts := holdOpens(h.opener, "a")

			require.NoError(t, h.c.Play(t.Context(), items("a", "b"), 0))
			require.Equal(t, "a", <-starts)

			st := h.await(t, func(st *State) bool { return st.Loading })
			require.NoError(t, tt.act(t.Context(), h, &st))

			release(h.opener, "a")

			st = h.settle(t)
			assert.Equal(t, tt.want, current(&st))
			assert.Equal(t, tt.wantState, st.Status)
			assert.False(t, st.Loading)

			if !tt.abandons {
				assert.Zero(t, h.opener.lateOpens(), "the open goes on")

				return
			}

			require.Eventually(t, func() bool { return h.opener.lateOpens() == 1 }, eventually, time.Millisecond,
				"the open is abandoned")
			loaded := h.loadedTracks(t)

			require.Eventually(t, func() bool {
				opened, closed := h.opener.counts()

				return opened-closed == loaded
			}, eventually, time.Millisecond, "the decoder that came late is closed")
		})
	}
}

// TestShutdownDuringOpen covers the controller stopping while an entry opens: Run waits for the
// open's goroutine, and closes the decoder it brings.
func TestShutdownDuringOpen(t *testing.T) {
	t.Parallel()

	h := newHarness(t, map[string]int{"a": 1000})
	starts := holdOpens(h.opener, "a")

	require.NoError(t, h.c.Play(t.Context(), items("a"), 0))
	require.Equal(t, "a", <-starts)

	stopped := make(chan struct{})

	go func() {
		h.stop()
		close(stopped)
	}()

	select {
	case <-stopped:
		require.FailNow(t, "the controller stopped before the open ended")
	case <-time.After(50 * time.Millisecond):
	}

	release(h.opener, "a")
	<-stopped

	opened, closed := h.opener.counts()
	assert.Equal(t, 1, opened)
	assert.Equal(t, 1, closed, "the decoder the open brought is closed")
	assert.Equal(t, 1, h.opener.lateOpens())
}

// errSeek is the failure of a seek that fails partway.
var errSeek = errors.New("seek failed partway")

// failingSeek is a stream that says it can seek, yet every seek fails.
type failingSeek struct {
	*seqStream
}

// Seek fails.
func (f *failingSeek) Seek(int) error { return errSeek }

// seekFailOpener opens through fakeOpener streams whose seeks fail.
type seekFailOpener struct {
	*fakeOpener
}

// Open returns a seekable stream whose seeks fail.
func (s *seekFailOpener) Open(ctx context.Context, item *queue.Item) (*decode.Decoded, error) {
	dec, err := s.fakeOpener.Open(ctx, item)
	if err != nil {
		return nil, err
	}

	stream, ok := dec.Stream.(*seqStream)
	if !ok {
		return nil, errMissing
	}

	dec.Stream = &failingSeek{seqStream: stream}

	return dec, nil
}

// TestOpenJobOffsets covers where an open starts:
//   - at its offset.
//   - from its start for a stream that cannot seek.
//   - opened again from its start when its seek fails partway.
//
// It also covers a real open failure reported as a PlayError.
func TestOpenJobOffsets(t *testing.T) {
	t.Parallel()

	entry := queue.Entry{Item: queue.Item{Source: "test", Ref: "a", Title: "Angel"}, ID: 3}

	// tests lists each opener with where the decoder starts and how many opens it takes.
	tests := []struct {
		opener func(fake *fakeOpener) Opener
		name   string
		start  time.Duration
		opens  int
	}{
		{name: "seekable", opener: func(fake *fakeOpener) Opener { return fake }, start: 2 * time.Second, opens: 1},
		{
			name: "cannot seek",
			opener: func(fake *fakeOpener) Opener {
				fake.remote = map[string]bool{"a": true}

				return fake
			},
			opens: 1,
		},
		{name: "seek fails", opener: func(fake *fakeOpener) Opener { return &seekFailOpener{fakeOpener: fake} }, opens: 2},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			fake := &fakeOpener{frames: map[string]int{"a": 5000}}
			job := openJob{opener: tt.opener(fake), entry: entry, offset: 2 * time.Second}

			dec, start, err := job.run(t.Context())
			require.NoError(t, err)
			assert.Equal(t, tt.start, start)
			require.NoError(t, dec.Stream.Close())

			opened, closed := fake.counts()
			assert.Equal(t, tt.opens, opened)
			assert.Equal(t, opened, closed, "the decoder whose seek failed is closed")
		})
	}

	job := openJob{opener: &fakeOpener{}, entry: entry, offset: 0}

	_, _, err := job.run(t.Context())
	require.ErrorIs(t, err, errMissing)

	var failure *queue.PlayError
	require.ErrorAs(t, err, &failure)
	assert.Equal(t, "Angel", failure.Title)
}

// loadedTracks returns how many tracks the engine holds: the one it decodes and the one queued
// after it.
//
// Parameters:
//   - t: the test.
//
// Returns:
//   - int: the count, from 0 to 2.
func (h *harness) loadedTracks(t *testing.T) int {
	t.Helper()

	count := 0

	err := h.c.view(t.Context(), func(context.Context) error {
		cur, next := h.c.engine.Tracks()
		if cur != nil {
			count++
		}

		if next != nil {
			count++
		}

		return nil
	})
	require.NoError(t, err)

	return count
}
