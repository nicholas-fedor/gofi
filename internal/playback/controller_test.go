// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package playback

import (
	"context"
	"errors"
	"math/rand/v2"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/rs/zerolog"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/internal/audio/decode"
	"github.com/nicholas-fedor/gofi/internal/audio/output"
	"github.com/nicholas-fedor/gofi/internal/playback/queue"
)

// delayOpener opens through fakeOpener after a delay, as a slow source does. It fails with the
// context's error when the open is abandoned first.
type delayOpener struct {
	*fakeOpener

	// delay is how long each open takes.
	delay time.Duration
}

// runnerFunc runs as the function it is.
type runnerFunc func(ctx context.Context) error

// errStopped is the failure the failing runner returns.
var errStopped = errors.New("stopped early")

// TestClosedController covers that a stopped controller closes subscriptions and stops the
// device. It also rejects further calls with ErrClosed.
func TestClosedController(t *testing.T) {
	t.Parallel()

	h := newHarness(t, map[string]int{"a": 1000})
	require.NoError(t, h.c.Play(t.Context(), items("a"), 0))

	states, err := h.c.Subscribe(t.Context())
	require.NoError(t, err)

	h.stop()

	for range states {
	}

	require.ErrorIs(t, h.c.Next(t.Context()), ErrClosed)
	_, err = h.c.State(t.Context())
	require.ErrorIs(t, err, ErrClosed)
	assert.False(t, h.sink.Playing())
}

// TestCanceledCaller covers that a call with a canceled context returns context.Canceled.
func TestCanceledCaller(t *testing.T) {
	t.Parallel()

	h := newHarness(t, map[string]int{})

	ctx, cancel := context.WithCancel(t.Context())
	cancel()

	require.ErrorIs(t, h.c.Stop(ctx), context.Canceled)
}

// Open opens item after the delay.
func (d *delayOpener) Open(ctx context.Context, item *queue.Item) (*decode.Decoded, error) {
	select {
	case <-time.After(d.delay):
	case <-ctx.Done():
		return nil, ctx.Err()
	}

	return d.fakeOpener.Open(ctx, item)
}

// TestRapidSkipsAreRaceFree skips and seeks while the device plays on another goroutine. The
// opens return at once in one subtest and after 3 ms in the other, where commands run while
// entries open. Some entries' items resume partway through, as podcast episodes do. Run with
// -race.
func TestRapidSkipsAreRaceFree(t *testing.T) {
	t.Parallel()

	for _, delay := range []time.Duration{0, 3 * time.Millisecond} {
		t.Run("opens taking "+delay.String(), func(t *testing.T) {
			t.Parallel()

			ctx := t.Context()
			fake := &fakeOpener{frames: uniform(2000, "a", "b", "c", "d", "e")}
			resumer := &fakeResumer{at: map[string]time.Duration{"b": 500 * time.Millisecond, "d": time.Second}}
			h := newHarnessWith(t, &delayOpener{fakeOpener: fake, delay: delay}, fake, resumer)
			require.NoError(t, h.c.Play(ctx, items("a", "b", "c", "d", "e"), 0))

			stop := make(chan struct{})

			var wg sync.WaitGroup

			wg.Go(func() {
				for {
					select {
					case <-stop:
						return
					default:
						h.sink.Advance(64)
					}
				}
			})

			for i := range 20 {
				require.NoError(t, h.c.Next(ctx))

				err := h.c.Seek(ctx, time.Duration(i)*50*time.Millisecond)
				if err != nil {
					require.ErrorIs(t, err, queue.ErrNothingPlaying)
				}

				// The device goroutine can play through the whole queue, so there may be nothing left.
				err = h.c.Prev(ctx)
				if err != nil {
					require.ErrorIs(t, err, queue.ErrNothingPlaying)
				}

				if i%4 == 0 {
					require.NoError(t, h.c.Toggle(ctx))
				}
			}

			close(stop)
			wg.Wait()

			st := h.settle(t)
			assert.Contains(t, []Status{StatusPlaying, StatusPaused, StatusStopped}, st.Status)
			assert.False(t, st.Loading)
		})
	}
}

// TestQueueEditsAreRaceFree edits the queue from several goroutines while the device plays on
// another goroutine. The edits are moves, removals, re-adds and jumps to entries. Each goroutine
// picks entries from the latest snapshot as the TUI does. Run with -race.
func TestQueueEditsAreRaceFree(t *testing.T) {
	t.Parallel()

	ctx := t.Context()
	queued := []string{"a", "b", "c", "d", "e", "f", "g", "h"}
	h := newHarness(t, uniform(500, queued...))
	require.NoError(t, h.c.SetRepeat(ctx, queue.RepeatAll))
	require.NoError(t, h.c.Play(ctx, items(queued...), 0))

	stop := make(chan struct{})

	var device sync.WaitGroup

	device.Go(func() {
		for {
			select {
			case <-stop:
				return
			default:
				h.sink.Advance(16)
			}
		}
	})

	// edits lists what each editor goroutine does with an entry it picked.
	edits := []func(ctx context.Context, entry queue.Entry) error{
		func(ctx context.Context, entry queue.Entry) error { return h.c.Move(ctx, entry.ID, 2) },
		func(ctx context.Context, entry queue.Entry) error { return h.c.Move(ctx, entry.ID, -3) },
		func(ctx context.Context, entry queue.Entry) error { return h.c.Jump(ctx, entry.ID) },
		func(ctx context.Context, entry queue.Entry) error {
			return errors.Join(h.c.Remove(ctx, entry.ID), h.c.Add(ctx, []queue.Item{entry.Item}))
		},
	}

	var editors sync.WaitGroup

	for i, edit := range edits {
		editors.Go(func() {
			rng := rand.New(rand.NewPCG(uint64(i), 9))

			for range 50 {
				// require cannot stop the test from another goroutine, so report and return.
				st, err := h.c.State(ctx)
				if err != nil {
					t.Errorf("read state: %v", err)

					return
				}

				err = edit(ctx, st.Queue[rng.IntN(len(st.Queue))])
				if err != nil {
					assert.ErrorIs(t, err, ErrNotFound, "only an entry removed meanwhile fails")
				}
			}
		})
	}

	editors.Wait()
	close(stop)
	device.Wait()

	st := h.settle(t)
	assert.Len(t, st.Queue, len(queued), "every removed entry was added back")
	assert.ElementsMatch(t, queued, refs(&st))

	seen := make(map[uint64]bool, len(st.Queue))
	for _, id := range entryIDs(&st) {
		assert.False(t, seen[id], "entry IDs are unique")

		seen[id] = true
	}

	if st.Current != 0 {
		assert.GreaterOrEqual(t, st.Index(), 0, "the current entry is queued")
	}
}

// TestSnapshotSharesQueue covers snapshots sharing the queue while it is unchanged. It also
// covers a subscriber reading an earlier snapshot while commands change the queue, which the
// race detector checks.
func TestSnapshotSharesQueue(t *testing.T) {
	t.Parallel()

	h := newHarness(t, uniform(1000, "a", "b", "c"))
	require.NoError(t, h.c.Play(t.Context(), items("a", "b", "c"), 0))

	held := h.settle(t)
	again, err := h.c.State(t.Context())
	require.NoError(t, err)
	assert.Equal(t, held.QueueVersion, again.QueueVersion)
	assert.Same(t, &held.Queue[0], &again.Queue[0], "an unchanged queue is shared")

	want := refs(&held)
	done := make(chan []string)

	go func() {
		var seen []string

		for range 100 {
			seen = refs(&held)
		}

		done <- seen
	}()

	require.NoError(t, h.c.Add(t.Context(), items("d")))
	require.NoError(t, h.c.Move(t.Context(), held.Queue[0].ID, 2))
	require.NoError(t, h.c.Remove(t.Context(), held.Queue[1].ID))

	assert.Equal(t, want, <-done)

	changed, err := h.c.State(t.Context())
	require.NoError(t, err)
	assert.NotEqual(t, held.QueueVersion, changed.QueueVersion)
	assert.Equal(t, want, refs(&held), "a held snapshot keeps its queue")
}

// TestSnapshotOutput covers the snapshot including the device the output plays through. When the
// output reopens its device at another rate, as it does between tracks at different rates, the
// next snapshot has the new rate.
func TestSnapshotOutput(t *testing.T) {
	t.Parallel()

	h := newHarness(t, uniform(1000, "a"))
	require.NoError(t, h.c.Play(t.Context(), items("a"), 0))

	st := h.settle(t)
	assert.Equal(t, output.Device{Backend: "audiotest", Format: "float32", SampleRate: testRate}, st.Output)

	h.sink.SetSampleRate(2 * testRate)

	st = h.settle(t)
	assert.Equal(t, 2*testRate, st.Output.SampleRate)
}

// TestSaved covers the saved queue of the current snapshot: the items in added order, the play
// order and the current entry. It also covers a stopped controller's ErrClosed.
func TestSaved(t *testing.T) {
	t.Parallel()

	h := newHarness(t, uniform(1000, "a", "b"))
	require.NoError(t, h.c.Play(t.Context(), items("a", "b"), 1))

	held := h.settle(t)

	saved, err := h.c.Saved(t.Context())
	require.NoError(t, err)

	want := held.Saved()
	assert.Equal(t, want.Items, saved.Items)
	assert.Equal(t, want.Order, saved.Order)
	assert.Equal(t, 1, saved.Current)

	h.stop()

	_, err = h.c.Saved(t.Context())
	require.ErrorIs(t, err, ErrClosed)
}

// TestInterval covers the position refreshing every tick while playing, and every 4 ticks while
// paused or stopped.
func TestInterval(t *testing.T) {
	t.Parallel()

	c := &Controller{tick: time.Second}

	for status, want := range map[Status]time.Duration{
		StatusPlaying: time.Second,
		StatusPaused:  idleTicks * time.Second,
		StatusStopped: idleTicks * time.Second,
	} {
		c.state.Status = status
		assert.Equal(t, want, c.interval(), status.String())
	}
}

// Run calls the function.
//
// Parameters:
//   - ctx: passed to the function.
//
// Returns:
//   - error: what the function returns.
func (f runnerFunc) Run(ctx context.Context) error {
	return f(ctx)
}

// TestSupervise covers logging a controller that failed, and logging nothing for one that
// stopped with its context.
func TestSupervise(t *testing.T) {
	t.Parallel()

	// tests lists each runner's outcome with whether the log has the failure.
	tests := []struct {
		err    error
		name   string
		logged bool
	}{
		{name: "clean stop", err: nil, logged: false},
		{name: "failure", err: errStopped, logged: true},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			var out strings.Builder

			log := zerolog.New(&out)

			Supervise(t.Context(), runnerFunc(func(context.Context) error { return tt.err }), &log)

			if !tt.logged {
				assert.Empty(t, out.String())

				return
			}

			assert.Contains(t, out.String(), "controller stopped")
			assert.Contains(t, out.String(), errStopped.Error())
		})
	}
}
