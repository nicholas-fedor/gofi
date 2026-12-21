// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package history

import (
	"context"
	"time"

	"github.com/rs/zerolog"

	"github.com/nicholas-fedor/gofi/internal/playback"
)

// Recorder keeps the plays that count.
type Recorder interface {
	// Record keeps a play.
	//
	// Parameters:
	//   - ctx: bounds the write.
	//   - heard: the play.
	//
	// Returns:
	//   - error: the write failure.
	Record(ctx context.Context, heard *Heard) error
}

// The log keeps the plays.
var _ Recorder = (*Log)(nil)

// Follow records the plays that count until ctx is canceled.
//
// It applies the play rule to the controller's snapshots. A play counts once it was heard for 30
// seconds, or to its end for a shorter entry. It only reads the snapshots and never changes
// playback, and it writes each play through rec. A failed write is logged, and the play is not
// tried again.
//
// Parameters:
//   - ctx: the lifetime of the follower.
//   - sub: the playback controller.
//   - rec: keeps the plays.
//   - log: receives the failures.
func Follow(ctx context.Context, sub playback.Subscriber, rec Recorder, log *zerolog.Logger) {
	states, err := sub.Subscribe(ctx)
	if err != nil {
		if ctx.Err() == nil {
			log.Warn().Err(err).Msg("could not follow the plays for the history")
		}

		return
	}

	var count counter

	for state := range states {
		counted := count.observe(&state, time.Now())

		for i := range counted {
			err = rec.Record(ctx, &counted[i])
			if err != nil && ctx.Err() == nil {
				log.Warn().Err(err).Msg("could not record a play in the history")
			}
		}
	}
}
