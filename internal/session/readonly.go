// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package session

import (
	"context"
	"errors"
	"fmt"

	"github.com/nicholas-fedor/gofi/internal/dirs"
	"github.com/nicholas-fedor/gofi/internal/settings"
	"github.com/nicholas-fedor/gofi/internal/store"
)

// errNotUpgraded is joined to [store.ErrSchemaOutdated] when a read finds a database an older gofi
// wrote.
//
// Only gofi itself upgrades such a database, and the error says how.
var errNotUpgraded = errors.New("start gofi to upgrade the database, or restart it if it runs")

// OpenReadOnly resolves gofi's directories and opens the database for reading only, for the
// commands that only read.
//
// It takes no instance lock. It reads alongside a running gofi, which keeps the lock and the
// database writer. It reads the same way when none runs. It creates no directory and runs no
// migration, so it never stands in the way of a gofi that starts meanwhile. A data directory gofi
// has not opened yet reads as an empty one. The read uses an empty database in memory with gofi's
// schema, so nothing is created on disk. Writes through the session's store and settings fail with
// [store.ErrReadOnly].
//
// A database an older gofi wrote cannot be read until gofi upgrades it. That is the case after an
// upgrade before gofi has started, or while the older gofi still runs. The open refuses it.
//
// Parameters:
//   - ctx: bounds opening the database.
//   - dataOverride: replaces the data directory when not empty.
//
// Returns:
//   - *Session: the session, which the caller closes.
//   - error: [store.ErrSchemaOutdated] joined with the advice to start gofi for a database an older gofi
//     wrote, [store.ErrNewerSchema] when a newer gofi wrote it, or the open failure.
func OpenReadOnly(ctx context.Context, dataOverride string) (*Session, error) {
	resolved, err := dirs.Resolve(dataOverride)
	if err != nil {
		return nil, fmt.Errorf("open session: %w", err)
	}

	db, err := store.OpenReadOnly(ctx, resolved.Database())

	switch {
	case errors.Is(err, store.ErrSchemaOutdated):
		return nil, fmt.Errorf("open session: %w (%w)", err, errNotUpgraded)
	case errors.Is(err, store.ErrNoDatabase):
		db, err = store.OpenEmpty(ctx)
	default:
		// The database is open, or failed to open.
	}

	if err != nil {
		return nil, fmt.Errorf("open session: %w", err)
	}

	return &Session{
		Dirs:     resolved,
		Store:    db,
		Settings: settings.New(db, settings.Builtin()),
		lock:     nil,
	}, nil
}
