// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package owner

import (
	"context"
	"errors"
	"fmt"

	"github.com/nicholas-fedor/gofi/internal/dirs"
	"github.com/nicholas-fedor/gofi/internal/ipc"
	"github.com/nicholas-fedor/gofi/internal/session"
	"github.com/nicholas-fedor/gofi/internal/settings"
	"github.com/nicholas-fedor/gofi/internal/store"
)

// ReadSettings runs fn with the settings of a data directory. While a gofi owns the directory,
// fn reads the running gofi's settings over its socket. Otherwise fn reads the database, opened
// read-only without the instance lock, so the read never stands in the way of a gofi that starts
// meanwhile, or reads the defaults when there is no database yet. A database an older gofi
// wrote is refused, since only gofi itself upgrades it.
//
// Parameters:
//   - ctx: bounds connecting, opening and fn.
//   - dataDir: the data directory override, or "" for the default.
//   - fn: the command to run.
//
// Returns:
//   - error: the failures of fn and of closing what it read, joined, [store.ErrSchemaOutdated]
//     joined with [session.ErrNotUpgraded], or the connect or open failure.
func ReadSettings(ctx context.Context, dataDir string, fn func(ctx context.Context, cfg settings.Lister) error) error {
	client, err := Dial(ctx, dataDir)

	switch {
	case err == nil:
		return errors.Join(fn(ctx, settings.Remote{Client: client, Registry: settings.Builtin()}), client.Close())
	case !errors.Is(err, ipc.ErrNotRunning):
		return err
	default:
		// No gofi runs, so the database is read here.
	}

	resolved, err := dirs.Resolve(dataDir)
	if err != nil {
		return fmt.Errorf("open settings: %w", err)
	}

	db, err := store.OpenReadOnly(ctx, resolved.Database())

	switch {
	case errors.Is(err, store.ErrNoDatabase):
		return fn(ctx, settings.Defaults{Registry: settings.Builtin()})
	case errors.Is(err, store.ErrSchemaOutdated):
		return fmt.Errorf("open settings: %w (%w)", err, session.ErrNotUpgraded)
	case err != nil:
		return fmt.Errorf("open settings: %w", err)
	default:
		return errors.Join(fn(ctx, settings.New(db, settings.Builtin())), db.Close())
	}
}

// WriteSettings runs fn with the settings of a data directory to change, as [Through] runs a
// command. While a gofi owns the directory, fn changes them through the running gofi, which
// writes each change itself and applies it at once. Otherwise fn changes them in the database,
// under the instance lock.
//
// Parameters:
//   - ctx: bounds connecting, opening and fn.
//   - dataDir: the data directory override, or "" for the default.
//   - fn: the command to run.
//
// Returns:
//   - error: the failures of fn and of closing what it changed, joined, or the connect or open
//     failure, such as for a gofi that holds the instance lock without answering on its socket.
func WriteSettings(
	ctx context.Context, dataDir string, fn func(ctx context.Context, cfg settings.Service) error,
) error {
	return Through(ctx, dataDir,
		func(ctx context.Context, client *ipc.Client) error {
			return fn(ctx, settings.Remote{Client: client, Registry: settings.Builtin()})
		},
		func(ctx context.Context, sess *session.Session) error { return fn(ctx, sess.Settings) },
	)
}
