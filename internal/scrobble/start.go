// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package scrobble

import (
	"context"

	"github.com/nicholas-fedor/gofi/internal/playback"
	"github.com/nicholas-fedor/gofi/internal/secrets"
)

// waitsForSecrets is the log message for a scrobbler that cannot open the secrets store at start.
const waitsForSecrets = "scrobbling to ListenBrainz and Last.fm waits for the secrets store"

// Start prepares a scrobbler and returns the function that runs it, for the player's wait group.
// Start itself runs before the TUI takes the terminal. When ListenBrainz or Last.fm is linked and
// the secrets holder cannot open its store without asking, Start opens the store through openNow,
// such as on the terminal gofi started on, and the holder keeps it. When that fails too, the
// scrobbler waits for the store: once the TUI unlocks the secrets file in the same holder, the
// plays that waited go out.
//
// Parameters:
//   - ctx: bounds the preparation, and cancels the scrobbler.
//   - ctrl: the controller to watch.
//   - deps: the database, the settings, the secrets holder, the network and the feed.
//   - openNow: opens the secrets store, asking for what it needs.
//
// Returns:
//   - func(): runs the scrobbler until ctx is canceled, and logs why it stopped if it failed.
func Start(ctx context.Context, ctrl playback.Subscriber, deps *Deps, openNow secrets.Opener) func() {
	unlock(ctx, deps, openNow)

	return func() {
		err := Run(ctx, ctrl, deps)
		if err != nil {
			deps.Log.Warn().Err(err).Msg("scrobbling stopped")
		}
	}
}

// unlock opens the secrets store through openNow when ListenBrainz or Last.fm is linked and the
// holder cannot open it without asking, as [Start] describes. A failure is logged, and the
// scrobbler then waits for the store.
//
// Parameters:
//   - ctx: bounds the query and the open.
//   - deps: the database, the secrets holder and the log.
//   - openNow: opens the secrets store, asking for what it needs.
func unlock(ctx context.Context, deps *Deps, openNow secrets.Opener) {
	linked, err := anyLinked(ctx, deps.Store)
	if err != nil {
		deps.Log.Warn().Err(err).Msg(waitsForSecrets)

		return
	}

	if !linked {
		return
	}

	_, err = deps.Secrets.Open(ctx)
	if err == nil {
		return
	}

	store, err := openNow(ctx)
	if err != nil {
		deps.Log.Warn().Err(err).Msg(waitsForSecrets)

		return
	}

	deps.Secrets.Keep(store)
}
