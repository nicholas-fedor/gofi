// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package followers

import (
	"context"
	"errors"
	"time"

	"github.com/rs/zerolog"

	"github.com/nicholas-fedor/gofi/internal/playback"
)

// Follower follows playback snapshots, such as a desktop integration.
type Follower interface {
	// Name names the follower in the log, such as notifications.
	Name() string
	// Run follows states until the channel closes or ctx ends. The first snapshot is the current
	// one. It returns nil once it is done and an error when it failed, to be run again. An error
	// wrapping [ErrUnavailable] on its first run means it cannot run on this system.
	Run(ctx context.Context, states <-chan playback.State) error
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

// integrationKey is the log key naming the follower.
const integrationKey = "integration"

// ErrUnavailable marks what a follower needs and this system lacks, such as a session bus.
var ErrUnavailable = errors.New("unavailable")

// Supervise runs follower on the snapshots of sub until ctx is canceled, it is done, or sub
// stops. When it fails, Supervise logs it and pauses (1 s at first, doubling to a minute). Then
// it subscribes again and runs it again. When it is unavailable at its first run, Supervise logs
// it at Info and returns, since gofi runs on without it.
//
// Parameters:
//   - ctx: cancellation for every run.
//   - sub: the snapshots, usually the playback controller.
//   - follower: the follower.
//   - log: receives the failures.
func Supervise(ctx context.Context, sub playback.Subscriber, follower Follower, log *zerolog.Logger) {
	pause := firstPause

	for runs := 0; ; runs++ {
		began := time.Now()

		err := run(ctx, sub, follower)

		switch {
		case err == nil || ctx.Err() != nil:
			return
		case runs == 0 && errors.Is(err, ErrUnavailable):
			log.Info().Err(err).Str(integrationKey, follower.Name()).Msg("integration is off")

			return
		case time.Since(began) >= longestPause:
			pause = firstPause
		default:
		}

		log.Warn().Err(err).Str(integrationKey, follower.Name()).Dur("retry", pause).Msg("integration stopped")

		select {
		case <-ctx.Done():
			return
		case <-time.After(pause):
		}

		pause = min(pauseGrowth*pause, longestPause)
	}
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
		// The controller stopped, so there is nothing more to follow.
		return nil
	}

	return follower.Run(ctx, states) //nolint:wrapcheck // Supervise logs the follower's error with its name.
}
