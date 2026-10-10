// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package settingscli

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

// defaults is the settings of a data directory without a database yet: every setting at its
// default.
type defaults struct {
	// registry defines the settings.
	registry *settings.Registry
}

// The defaults are what the commands read before gofi first opened the data directory.
var _ Reader = defaults{registry: nil}

// Read runs fn with the settings of a data directory. While a gofi owns the directory, fn reads
// the running gofi's settings over its socket. Otherwise fn reads the database, opened read-only
// without the instance lock, so the read never stands in the way of a gofi that starts meanwhile,
// or reads the defaults when there is no database yet. A database an older gofi wrote, as after
// an upgrade before gofi has started once, is migrated first under the instance lock, as
// [session.Open] migrates it, and fn reads it there.
//
// Parameters:
//   - ctx: bounds connecting, opening and fn.
//   - dataDir: the data directory override, or "" for the default.
//   - fn: the command to run.
//
// Returns:
//   - error: the failures of fn and of closing what it read, joined, or the connect or open
//     failure, such as [instance.ErrAlreadyRunning] for a database to migrate while a gofi that
//     does not answer on its socket holds the lock.
func Read(ctx context.Context, dataDir string, fn func(ctx context.Context, cfg Reader) error) error {
	resolved, err := dirs.Resolve(dataDir)
	if err != nil {
		return fmt.Errorf("open settings: %w", err)
	}

	running, err := throughInstance(ctx, &resolved, func(ctx context.Context, cfg Writer) error { return fn(ctx, cfg) })
	if running || err != nil {
		return err
	}

	db, err := store.OpenReadOnly(ctx, resolved.Database())

	switch {
	case errors.Is(err, store.ErrNoDatabase):
		return fn(ctx, defaults{registry: settings.Builtin()})
	case errors.Is(err, store.ErrSchemaOutdated):
		return underLock(ctx, dataDir, func(ctx context.Context, cfg Writer) error { return fn(ctx, cfg) })
	case err != nil:
		return fmt.Errorf("open settings: %w", err)
	default:
		return errors.Join(fn(ctx, settings.New(db, settings.Builtin())), db.Close())
	}
}

// Write runs fn with the settings of a data directory to change. While a gofi owns the
// directory, fn changes them through the running gofi, which writes each change itself and
// applies it at once. Otherwise fn changes them in the database, under the instance lock.
//
// Parameters:
//   - ctx: bounds connecting, opening and fn.
//   - dataDir: the data directory override, or "" for the default.
//   - fn: the command to run.
//
// Returns:
//   - error: the failures of fn and of closing what it changed, joined, or the connect or open
//     failure, such as for a gofi that holds the instance lock without answering on its socket.
func Write(ctx context.Context, dataDir string, fn func(ctx context.Context, cfg Writer) error) error {
	resolved, err := dirs.Resolve(dataDir)
	if err != nil {
		return fmt.Errorf("open settings: %w", err)
	}

	running, err := throughInstance(ctx, &resolved, fn)
	if running || err != nil {
		return err
	}

	return underLock(ctx, dataDir, fn)
}

// Get returns the default of key.
//
// Parameters:
//   - _: the context, which the defaults do not need.
//   - key: the setting's key.
//
// Returns:
//   - settings.Value: the default value.
//   - error: [settings.ErrUnknownKey] for an unknown key.
func (d defaults) Get(_ context.Context, key string) (settings.Value, error) {
	def, err := d.registry.Lookup(key)
	if err != nil {
		return settings.Value{}, err //nolint:wrapcheck // The lookup names the key already.
	}

	return settings.Value{Text: def.Default, Def: def, Default: true}, nil
}

// List returns every setting at its default, in registry order.
//
// Parameters:
//   - _: the context, which the defaults do not need.
//
// Returns:
//   - []settings.Value: the default values.
//   - error: always nil.
func (d defaults) List(_ context.Context) ([]settings.Value, error) {
	defs := d.registry.Defs()
	values := make([]settings.Value, 0, len(defs))

	for _, def := range defs {
		values = append(values, settings.Value{Text: def.Default, Def: def, Default: true})
	}

	return values, nil
}

// underLock runs fn with the settings of a data directory no gofi answers for, in a session that
// holds the instance lock while fn runs. Opening the session migrates a database an older gofi
// wrote, backing it up first.
//
// Parameters:
//   - ctx: bounds opening and fn.
//   - dataDir: the data directory override, or "" for the default.
//   - fn: the command to run.
//
// Returns:
//   - error: the failures of fn and of closing the session, joined, or the open failure, such as
//     [instance.ErrAlreadyRunning] while another gofi holds the lock.
func underLock(ctx context.Context, dataDir string, fn func(ctx context.Context, cfg Writer) error) error {
	sess, err := session.Open(ctx, dataDir)
	if err != nil {
		return fmt.Errorf("open settings: %w", err)
	}

	return errors.Join(fn(ctx, sess.Settings), sess.Close())
}

// throughInstance runs fn with the settings of the gofi that owns a data directory, when one
// runs.
//
// Parameters:
//   - ctx: bounds connecting and fn.
//   - resolved: the data directory's paths, which name the socket.
//   - fn: the command to run.
//
// Returns:
//   - bool: whether a gofi runs, and so whether fn ran.
//   - error: the failures of fn and of closing the connection, joined, or the connect failure
//     other than [ipc.ErrNotRunning].
func throughInstance(ctx context.Context, resolved *dirs.Dirs, fn func(ctx context.Context, cfg Writer) error) (
	bool, error,
) {
	client, err := ipc.Dial(ctx, resolved.Socket())

	switch {
	case errors.Is(err, ipc.ErrNotRunning):
		return false, nil
	case err != nil:
		return false, fmt.Errorf("reach the running gofi: %w", err)
	default:
		return true, errors.Join(fn(ctx, newRemote(client, settings.Builtin())), client.Close())
	}
}
