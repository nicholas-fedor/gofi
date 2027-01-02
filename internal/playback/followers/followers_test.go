// Copyright (c) Nicholas Fedor 2027 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package followers

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"sync/atomic"
	"testing"
	"testing/synctest"
	"time"

	"github.com/rs/zerolog"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/internal/playback"
)

// errLost is the failure of a follower whose bus connection closed.
var errLost = errors.New("connection closed")

// gate is a gate the test opens and closes.
type gate struct {
	// err fails every read when set.
	err error
	// changes tells the supervisor of each change.
	changes chan struct{}
	// on reports whether the gate is open.
	on atomic.Bool
}

// subscriber hands out subscriptions that hold the current snapshot, and remembers them.
type subscriber struct {
	// err fails every subscription when set.
	err error
	// ctxs are the subscriptions' contexts, in order.
	ctxs []context.Context
}

// follower runs as its script says, one result a run, and remembers when each run began.
type follower struct {
	// script is how long each run lasts and what it returns.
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

// Enabled reports whether the gate is open.
//
// Returns:
//   - bool: whether it is open.
//   - error: g.err.
func (g *gate) Enabled(context.Context) (bool, error) {
	return g.on.Load(), g.err
}

// Changes returns the gate's changes.
//
// Returns:
//   - <-chan struct{}: the changes.
func (g *gate) Changes(context.Context) <-chan struct{} {
	return g.changes
}

// set opens or closes the gate, and waits for the supervisor to take it in.
//
// Parameters:
//   - on: whether the gate opens.
func (g *gate) set(on bool) {
	g.on.Store(on)
	g.changes <- struct{}{}

	synctest.Wait()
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

// Run takes the first snapshot and runs the next step of the script, or returns nil once the script
// is done.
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

// pauses returns the pauses between the runs, from the end of each run to the start of the next.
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

// TestSupervise covers the runs of a follower:
//   - done at once.
//   - unavailable at its first run.
//   - failing with pauses that double to a minute.
//   - a long run that starts the pauses over.
//   - an unavailable system after a run that worked, which is retried.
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

				Supervise(t.Context(), sub, AlwaysOn, f, &log)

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

// TestSuperviseStops covers ending the supervision. Either the context is canceled during a pause,
// or the controller stopped and nothing subscribes.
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
				Supervise(ctx, &subscriber{err: nil, ctxs: nil}, AlwaysOn, f, &log)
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

		Supervise(t.Context(), &subscriber{err: errors.New("the controller stopped"), ctxs: nil}, AlwaysOn, f, &log)

		assert.Empty(t, f.began)
	})
}

// TestSuperviseGate covers a follower behind a gate.
//
// The follower does not run while the gate is closed. A run starts at once each time the gate opens
// and ends as it closes, with nothing logged. A gate that cannot be read stays as it was last read,
// and counts as open before that.
func TestSuperviseGate(t *testing.T) {
	t.Parallel()

	t.Run("open and close", func(t *testing.T) {
		t.Parallel()

		synctest.Test(t, func(t *testing.T) {
			var buf bytes.Buffer

			log := zerolog.New(&buf)
			ctx, cancel := context.WithCancel(t.Context())
			g := &gate{err: nil, changes: make(chan struct{}), on: atomic.Bool{}}
			f := &follower{script: []step{{err: nil, lasts: time.Hour}, {err: nil, lasts: time.Hour}}, began: nil, firsts: nil}
			done := make(chan struct{})

			go func() {
				Supervise(ctx, &subscriber{err: nil, ctxs: nil}, g, f, &log)
				close(done)
			}()

			synctest.Wait()
			assert.Empty(t, f.began, "a closed gate runs nothing")

			g.set(true)
			assert.Len(t, f.began, 1)

			opened := time.Now()

			time.Sleep(time.Minute)
			g.set(false)
			g.set(true)
			require.Len(t, f.began, 2)
			assert.Equal(t, time.Minute, f.began[1].Sub(opened), "the gate opening again starts a run at once")

			cancel()
			<-done

			assert.Empty(t, buf.String(), "a closed gate is no failure")
		})
	})

	t.Run("unreadable", func(t *testing.T) {
		t.Parallel()

		synctest.Test(t, func(t *testing.T) {
			var buf bytes.Buffer

			log := zerolog.New(&buf)
			g := &gate{err: errors.New("database is locked"), changes: nil, on: atomic.Bool{}}
			f := &follower{script: nil, began: nil, firsts: nil}

			Supervise(t.Context(), &subscriber{err: nil, ctxs: nil}, g, f, &log)

			assert.Len(t, f.began, 1, "a gate that cannot be read counts as open")
			assert.Contains(t, buf.String(), "could not read whether the integration runs")
		})
	})

	t.Run("unreadable once closed", func(t *testing.T) {
		t.Parallel()

		synctest.Test(t, func(t *testing.T) {
			log := zerolog.Nop()
			g := &gate{err: nil, changes: make(chan struct{}), on: atomic.Bool{}}
			f := &follower{script: []step{{err: nil, lasts: time.Hour}}, began: nil, firsts: nil}

			go Supervise(t.Context(), &subscriber{err: nil, ctxs: nil}, g, f, &log)

			synctest.Wait()

			g.err = errors.New("database is locked")
			g.set(false)
			assert.Empty(t, f.began, "the gate stays closed")

			g.err = nil
			g.set(true)
			assert.Len(t, f.began, 1)
		})
	})
}

// TestAlwaysOn covers the gate of a follower that always runs.
func TestAlwaysOn(t *testing.T) {
	t.Parallel()

	on, err := AlwaysOn.Enabled(t.Context())
	require.NoError(t, err)
	assert.True(t, on)
	assert.Nil(t, AlwaysOn.Changes(t.Context()))
}
