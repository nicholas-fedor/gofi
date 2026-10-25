// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package followers

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"testing"
	"testing/synctest"
	"time"

	"github.com/rs/zerolog"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/internal/playback"
)

// errLost stands in for a follower whose bus connection closed.
var errLost = errors.New("connection closed")

// subscriber hands out subscriptions that hold the current snapshot, and remembers them.
type subscriber struct {
	// err fails every subscription when set.
	err error
	// ctxs are the subscriptions' contexts, in order.
	ctxs []context.Context
}

// follower runs as its script says, one result a run, and remembers when each run began.
type follower struct {
	// script is what each run does: how long it lasts and what it returns.
	script []step
	// began is when each run began.
	began []time.Time
	// firsts is the first snapshot of each run.
	firsts []uint64
}

// step is one run of a follower.
type step struct {
	// err is what the run returns.
	err error
	// lasts is how long the run follows before it returns.
	lasts time.Duration
}

// Subscribe returns a channel with the current snapshot.
//
// Parameters:
//   - ctx: the subscription's lifetime.
//
// Returns:
//   - <-chan playback.State: the snapshots.
//   - error: s.err.
func (s *subscriber) Subscribe(ctx context.Context) (<-chan playback.State, error) {
	if s.err != nil {
		return nil, s.err
	}

	s.ctxs = append(s.ctxs, ctx)

	states := make(chan playback.State, 1)
	states <- playback.State{Version: uint64(len(s.ctxs))}

	return states, nil
}

// Name names the follower.
//
// Returns:
//   - string: test.
func (f *follower) Name() string {
	return "test"
}

// Run takes the first snapshot and runs the next step of the script, or returns nil once the
// script is done.
//
// Parameters:
//   - ctx: the run's lifetime.
//   - states: the snapshots.
//
// Returns:
//   - error: the step's result, or ctx's error when ctx ends first.
func (f *follower) Run(ctx context.Context, states <-chan playback.State) error {
	f.began = append(f.began, time.Now())
	f.firsts = append(f.firsts, (<-states).Version)

	if len(f.script) == 0 {
		return nil
	}

	next := f.script[0]
	f.script = f.script[1:]

	select {
	case <-ctx.Done():
		return fmt.Errorf("run: %w", ctx.Err())
	case <-time.After(next.lasts):
		return next.err
	}
}

// pauses returns the pauses between the runs: from the end of each run to the start of the
// next.
//
// Parameters:
//   - lasted: how long each run lasted, in order.
//
// Returns:
//   - []time.Duration: the pauses.
func (f *follower) pauses(lasted ...time.Duration) []time.Duration {
	pauses := make([]time.Duration, 0, len(f.began))
	for i := 1; i < len(f.began); i++ {
		pauses = append(pauses, f.began[i].Sub(f.began[i-1])-lasted[i-1])
	}

	return pauses
}

// TestSupervise covers the runs of a follower: done at once, unavailable at its first run,
// failing with pauses that double to a minute, a long run that starts the pauses over, and an
// unavailable system after a run that worked, which is retried.
func TestSupervise(t *testing.T) {
	t.Parallel()

	failing := func(n int, err error) []step {
		steps := make([]step, n)
		for i := range steps {
			steps[i] = step{err: err, lasts: 0}
		}

		return steps
	}

	tests := []struct {
		name   string
		script []step
		pauses []time.Duration
		logged string
	}{
		{name: "done", script: nil, pauses: []time.Duration{}, logged: ""},
		{
			name:   "unavailable",
			script: []step{{err: fmt.Errorf("no bus: %w", ErrUnavailable), lasts: 0}},
			pauses: []time.Duration{}, logged: `"level":"info"`,
		},
		{
			name:   "failing",
			script: failing(8, errLost),
			pauses: []time.Duration{
				time.Second, 2 * time.Second, 4 * time.Second, 8 * time.Second, 16 * time.Second,
				32 * time.Second, time.Minute, time.Minute,
			},
			logged: `"level":"warn"`,
		},
		{
			name: "long run",
			script: []step{
				{err: errLost, lasts: 0}, {err: errLost, lasts: 0}, {err: errLost, lasts: time.Minute},
			},
			pauses: []time.Duration{time.Second, 2 * time.Second, time.Second},
			logged: `"retry":1000`,
		},
		{
			name:   "unavailable later",
			script: []step{{err: errLost, lasts: 0}, {err: fmt.Errorf("no bus: %w", ErrUnavailable), lasts: 0}},
			pauses: []time.Duration{time.Second, 2 * time.Second},
			logged: `"integration":"test"`,
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			synctest.Test(t, func(t *testing.T) {
				var buf bytes.Buffer

				log := zerolog.New(&buf)
				sub := &subscriber{err: nil, ctxs: nil}
				f := &follower{script: tc.script, began: nil, firsts: nil}
				lasted := make([]time.Duration, 0, len(tc.script))

				for _, s := range tc.script {
					lasted = append(lasted, s.lasts)
				}

				Supervise(t.Context(), sub, f, &log)

				assert.Equal(t, tc.pauses, f.pauses(lasted...))
				assert.Contains(t, buf.String(), tc.logged)

				for i, ctx := range sub.ctxs {
					require.Error(t, ctx.Err(), "the subscription of run %d ends with the run", i)
					assert.Equal(t, uint64(i+1), f.firsts[i], "each run has a subscription of its own")
				}
			})
		})
	}
}

// TestSuperviseStops covers ending the supervision: a context canceled during a pause, and a
// controller that stopped, so that nothing subscribes.
func TestSuperviseStops(t *testing.T) {
	t.Parallel()

	t.Run("canceled", func(t *testing.T) {
		t.Parallel()

		synctest.Test(t, func(t *testing.T) {
			ctx, cancel := context.WithCancel(t.Context())
			f := &follower{script: []step{{err: errLost, lasts: 0}}, began: nil, firsts: nil}
			done := make(chan struct{})
			log := zerolog.Nop()

			go func() {
				Supervise(ctx, &subscriber{err: nil, ctxs: nil}, f, &log)
				close(done)
			}()

			time.Sleep(500 * time.Millisecond)
			cancel()
			<-done

			assert.Len(t, f.began, 1, "a canceled pause runs nothing more")
		})
	})

	t.Run("stopped", func(t *testing.T) {
		t.Parallel()

		f := &follower{script: nil, began: nil, firsts: nil}
		log := zerolog.Nop()

		Supervise(t.Context(), &subscriber{err: errors.New("the controller stopped"), ctxs: nil}, f, &log)

		assert.Empty(t, f.began)
	})
}
