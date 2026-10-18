// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package resume

import (
	"context"
	"fmt"

	"github.com/rs/zerolog"

	"github.com/nicholas-fedor/gofi/internal/playback"
	"github.com/nicholas-fedor/gofi/internal/store"
)

// Restore loads the saved queue into the controller, stopped, with the current entry at its
// saved position for play to resume from.
//
// Parameters:
//   - ctx: cancellation for the load and the restore.
//   - ctrl: the controller to restore into.
//   - db: the store that holds the saved queue.
//
// Returns:
//   - error: the load or restore failure.
func Restore(ctx context.Context, ctrl *playback.Controller, db *store.Store) error {
	saved, err := Load(ctx, db)
	if err != nil {
		return fmt.Errorf("load queue: %w", err)
	}

	err = ctrl.Restore(ctx, &saved)
	if err != nil {
		return fmt.Errorf("restore queue: %w", err)
	}

	return nil
}

// Follow saves the queue as it changes until ctx is canceled, and once more then, as [Run] does
// at the [DefaultInterval], and logs why the saves stopped if they failed.
//
// Parameters:
//   - ctx: cancellation for the saver.
//   - ctrl: the controller whose queue is saved.
//   - db: the store that holds the saved queue.
//   - log: the logger for save failures.
func Follow(ctx context.Context, ctrl *playback.Controller, db *store.Store, log *zerolog.Logger) {
	err := Run(ctx, ctrl, db, DefaultInterval)
	if err != nil {
		log.Error().Err(err).Msg("could not save the queue")
	}
}
