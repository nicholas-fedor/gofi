// Copyright (c) Nicholas Fedor 2027 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package followers

import (
	"context"
	"errors"
	"sync"
	"time"

	"github.com/rs/zerolog"

	"github.com/nicholas-fedor/gofi/internal/playback"
)

// Follower follows playback snapshots, such as a desktop integration.
type Follower interface {
	// Name names the follower in the log, such as notifications.
	Name() string
	// Run follows states until the channel closes or ctx ends.
	//
	// The first snapshot is the current one. It returns nil once it is done and an error when it
	// failed, to be run again. An error wrapping [ErrUnavailable] on its first run means it cannot
	// run on this system.
	Run(ctx context.Context, states <-chan playback.State) error
}

// Gate says whether a follower runs, such as a setting that turns it on and off.
type Gate interface {
	// Enabled reports whether the follower runs now.
	Enabled(ctx context.Context) (bool, error)
	// Changes returns a channel that receives a value after the answer may have changed, or nil for
	// a gate that never changes, and closes it once ctx ends.
	Changes(ctx context.Context) <-chan struct{}
}

// alwaysOn is the gate of a follower that always runs.
type alwaysOn struct{}

// supervisor runs one follower while its gate is open.
type supervisor struct {
	// sub hands out the snapshots.
	sub playback.Subscriber
	// gate says whether the follower runs.
	gate Gate
	// follower is what runs while the gate is open.
	follower Follower
	// log receives the failures.
	log *zerolog.Logger
	// ran reports whether the follower ran before.
	ran bool
	// wasOpen is the gate's last answer, or true before the first.
	wasOpen bool
}

// The pauses between the runs of a follower that fails.
const (
	// firstPause is the pause after the first failure.
	firstPause = time.Second
	// longestPause is the longest pause, which each failure grows the pause toward. A run that
	// lasted this long starts the pauses over.
	longestPause = time.Minute
	// pauseGrowth is what each failure multiplies the pause by.
	pauseGrowth = 2
)

// integrationKey is the log key for the follower's name.
const integrationKey = "integration"

// ErrUnavailable marks what a follower needs and this system lacks, such as a session bus.
var ErrUnavailable = errors.New("unavailable")

// AlwaysOn is the gate of a follower that always runs.
var AlwaysOn Gate = alwaysOn{}

// Supervise runs follower on the snapshots of sub while gate is open. It runs until ctx is
// canceled, the follower is done, or sub stops.
//
// When the follower fails, Supervise logs it and pauses (1 s at first, doubling to a minute). Then
// it subscribes again and runs it again. When the follower is unavailable at its first run,
// Supervise logs it at Info and returns, since gofi runs on without it.
//
// When the gate closes, the run ends, and the next opening starts one at once. A gate that cannot
// be read stays as it was last read, and counts as open before that.
//
// Parameters:
//   - ctx: cancellation for every run.
//   - sub: the snapshots, such as the playback controller.
//   - gate: whether the follower runs, such as [AlwaysOn].
//   - follower: the follower.
//   - log: receives the failures.
func Supervise(ctx context.Context, sub playback.Subscriber, gate Gate, follower Follower, log *zerolog.Logger) {
	s := &supervisor{sub: sub, gate: gate, follower: follower, log: log, ran: false, wasOpen: true}
	changes := gate.Changes(ctx)

	for s.waitOpen(ctx, changes) {
		if s.whileOpen(ctx, changes) {
			return
		}
	}
}

// Changes returns nil, since the gate never changes.
//
// Returns:
//   - <-chan struct{}: nil.
func (alwaysOn) Changes(context.Context) <-chan struct{} {
	return nil
}

// Enabled reports that the follower runs.
//
// Returns:
//   - bool: true.
//   - error: nil.
func (alwaysOn) Enabled(context.Context) (bool, error) {
	return true, nil
}

// open reads the gate. One that cannot be read stays as it was last read, and counts as open before
// that.
//
// Parameters:
//   - ctx: bounds the read.
//
// Returns:
//   - bool: whether the follower runs.
func (s *supervisor) open(ctx context.Context) bool {
	on, err := s.gate.Enabled(ctx)
	if err != nil {
		s.log.Warn().Err(err).Str(integrationKey, s.follower.Name()).Msg("could not read whether the integration runs")

		return s.wasOpen
	}

	s.wasOpen = on

	return on
}

// runs starts the follower again after each failure until it is done or the context ends. It also
// stops when the follower is unavailable at its first run.
//
// Parameters:
//   - ctx: cancellation for the runs, which also ends when the gate closes.
//
// Returns:
//   - bool: whether the supervision is over, rather than ctx ending.
func (s *supervisor) runs(ctx context.Context) bool {
	pause := firstPause

	for {
		began := time.Now()
		err := run(ctx, s.sub, s.follower)
		first := !s.ran

		s.ran = true

		switch {
		case ctx.Err() != nil:
			return false
		case err == nil:
			return true
		case first && errors.Is(err, ErrUnavailable):
			s.log.Info().Err(err).Str(integrationKey, s.follower.Name()).Msg("integration is off")

			return true
		case time.Since(began) >= longestPause:
			pause = firstPause
		default:
		}

		s.log.Warn().Err(err).Str(integrationKey, s.follower.Name()).Dur("retry", pause).Msg("integration stopped")

		select {
		case <-ctx.Done():
			return false
		case <-time.After(pause):
		}

		pause = min(pauseGrowth*pause, longestPause)
	}
}

// waitOpen waits until the gate is open.
//
// Parameters:
//   - ctx: ends the wait.
//   - changes: the gate's changes.
//
// Returns:
//   - bool: whether the gate opened, rather than ctx ending.
func (s *supervisor) waitOpen(ctx context.Context, changes <-chan struct{}) bool {
	for !s.open(ctx) {
		select {
		case <-ctx.Done():
			return false
		case _, ok := <-changes:
			if !ok {
				return false
			}
		}
	}

	return ctx.Err() == nil
}

// watch cancels the runs once the gate closes.
//
// Parameters:
//   - ctx: the runs' context, which ends the watch.
//   - cancel: ends the runs.
//   - changes: the gate's changes.
func (s *supervisor) watch(ctx context.Context, cancel context.CancelFunc, changes <-chan struct{}) {
	for {
		select {
		case <-ctx.Done():
			return
		case _, ok := <-changes:
			if !ok || !s.open(ctx) {
				cancel()

				return
			}
		}
	}
}

// whileOpen runs the follower until the gate closes.
//
// Parameters:
//   - ctx: cancellation for the runs.
//   - changes: the gate's changes.
//
// Returns:
//   - bool: whether the supervision is over.
func (s *supervisor) whileOpen(ctx context.Context, changes <-chan struct{}) bool {
	runCtx, cancel := context.WithCancel(ctx)

	var watching sync.WaitGroup

	watching.Go(func() { s.watch(runCtx, cancel, changes) })

	over := s.runs(runCtx)

	cancel()
	watching.Wait()

	return over || ctx.Err() != nil
}

// run subscribes to sub and runs follower once, ending the subscription when it returns.
//
// Parameters:
//   - ctx: cancellation for the run.
//   - sub: the snapshots.
//   - follower: the follower.
//
// Returns:
//   - error: the follower's failure, or nil when it is done or sub stopped.
func run(ctx context.Context, sub playback.Subscriber, follower Follower) error {
	ctx, cancel := context.WithCancel(ctx)
	defer cancel()

	states, err := sub.Subscribe(ctx)
	if err != nil {
		// The controller has stopped, and the state stays as it is.
		return nil
	}

	return follower.Run(ctx, states) //nolint:wrapcheck // Supervise logs the follower's error with its name.
}
