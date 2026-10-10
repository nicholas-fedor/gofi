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

// OpenReadOnly resolves gofi's directories and opens the database for reading only, for the
// commands that only read. It takes no instance lock, so it reads alongside a running gofi, which
// keeps the lock and the database writer, and reads the same way when none runs. It creates no
// directory and runs no migration, so it never stands in the way of a gofi that starts meanwhile.
// A data directory gofi has not opened yet reads as an empty one, from an empty database in
// memory with gofi's schema, so nothing is created on disk. Writes through the session's store
// and settings fail with [store.ErrReadOnly].
//
// A database an older gofi wrote, as after an upgrade before gofi has started once, cannot be read
// until it is migrated. A running gofi has migrated its database already, so then none runs, and
// the session opens as [Open] opens it: it takes the instance lock and migrates the database,
// backing it up first, and holds the lock until it closes. A gofi that took the lock meanwhile
// refuses it with [instance.ErrAlreadyRunning].
//
// Parameters:
//   - ctx: bounds opening the database.
//   - dataOverride: replaces the data directory when not empty.
//
// Returns:
//   - *Session: the session, which the caller closes.
//   - error: [instance.ErrAlreadyRunning] when the database needs migrating while a gofi holds
//     the lock, [store.ErrNewerSchema] when a newer gofi wrote the database, or the open failure.
func OpenReadOnly(ctx context.Context, dataOverride string) (*Session, error) {
	resolved, err := dirs.Resolve(dataOverride)
	if err != nil {
		return nil, fmt.Errorf("open session: %w", err)
	}

	db, err := store.OpenReadOnly(ctx, resolved.Database())

	switch {
	case errors.Is(err, store.ErrSchemaOutdated):
		return Open(ctx, dataOverride)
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
