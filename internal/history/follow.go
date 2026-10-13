// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package history

import (
	"context"
	"time"

	"github.com/rs/zerolog"

	"github.com/nicholas-fedor/gofi/internal/playback"
	"github.com/nicholas-fedor/gofi/internal/store"
)

// Subscriber streams playback snapshots.
type Subscriber interface {
	// Subscribe delivers the latest snapshot until ctx is canceled, then closes the channel.
	Subscribe(ctx context.Context) (<-chan playback.State, error)
}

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

// The playback controller streams the snapshots, and the log keeps the plays.
var (
	_ Subscriber = (*playback.Controller)(nil)
	_ Recorder   = (*Log)(nil)
)

// Start returns the function that follows the controller of a gofi session and records the plays
// in its database until ctx is canceled, for the player's wait group.
//
// Parameters:
//   - ctx: the lifetime of the follower.
//   - sub: the playback controller.
//   - db: the session's database.
//   - log: receives the failures.
//
// Returns:
//   - func(): runs the follower.
func Start(ctx context.Context, sub Subscriber, db *store.Store, log *zerolog.Logger) func() {
	plays := NewLog(db)

	return func() { Follow(ctx, sub, plays, log) }
}

// Follow records the plays that count, as [counter] applies the play rule to the controller's
// snapshots, until ctx is canceled. It only reads the snapshots, never changes playback, and
// writes each play through rec. A failed write is logged, and the play is not tried again.
//
// Parameters:
//   - ctx: the lifetime of the follower.
//   - sub: the playback controller.
//   - rec: keeps the plays.
//   - log: receives the failures.
func Follow(ctx context.Context, sub Subscriber, rec Recorder, log *zerolog.Logger) {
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
