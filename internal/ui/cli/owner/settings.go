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

// SettingsReader reads settings: those of the running gofi over its socket, or those in the
// database while no gofi runs.
type SettingsReader interface {
	// Get returns the value of key.
	Get(ctx context.Context, key string) (settings.Value, error)
	// List returns every setting's value, in registry order.
	List(ctx context.Context) ([]settings.Value, error)
}

// SettingsWriter changes settings: through the running gofi, so that it applies them at once,
// or in the database while no gofi runs.
type SettingsWriter interface {
	SettingsReader
	// Set validates args for key and stores the result.
	Set(ctx context.Context, key string, args []string) (settings.Value, error)
	// Reset restores key to its default, or every setting when key is "".
	Reset(ctx context.Context, key string) error
	// SetAll validates and stores several settings in one write, returning the keys set.
	SetAll(ctx context.Context, values map[string][]string) ([]string, error)
}

// defaultSettings is the settings of a data directory without a database yet: every setting at
// its default.
type defaultSettings struct {
	// registry defines the settings.
	registry *settings.Registry
}

// The settings commands read and change: the database's while no gofi runs, and every
// setting's default before gofi first opened the data directory.
var (
	_ SettingsWriter = (*settings.Settings)(nil)
	_ SettingsReader = defaultSettings{registry: nil}
)

// ReadSettings runs fn with the settings of a data directory. While a gofi owns the directory,
// fn reads the running gofi's settings over its socket. Otherwise fn reads the database, opened
// read-only without the instance lock, so the read never stands in the way of a gofi that starts
// meanwhile, or reads the defaults when there is no database yet. A database an older gofi
// wrote, as after an upgrade before gofi has started once, is migrated first under the instance
// lock, as [session.Open] migrates it, and fn reads it there.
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
func ReadSettings(ctx context.Context, dataDir string, fn func(ctx context.Context, cfg SettingsReader) error) error {
	client, err := Dial(ctx, dataDir)

	switch {
	case err == nil:
		return errors.Join(fn(ctx, newRemoteSettings(client, settings.Builtin())), client.Close())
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
		return fn(ctx, defaultSettings{registry: settings.Builtin()})
	case errors.Is(err, store.ErrSchemaOutdated):
		sess, openErr := session.Open(ctx, dataDir)
		if openErr != nil {
			return fmt.Errorf("open settings: %w", openErr)
		}

		return errors.Join(fn(ctx, sess.Settings), sess.Close())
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
func WriteSettings(ctx context.Context, dataDir string, fn func(ctx context.Context, cfg SettingsWriter) error) error {
	return Through(ctx, dataDir,
		func(ctx context.Context, client *ipc.Client) error {
			return fn(ctx, newRemoteSettings(client, settings.Builtin()))
		},
		func(ctx context.Context, sess *session.Session) error { return fn(ctx, sess.Settings) },
	)
}

// Get returns the default of key.
//
// Parameters:
//   - _: the context, which the defaultSettings do not need.
//   - key: the setting's key.
//
// Returns:
//   - settings.Value: the default value.
//   - error: [settings.ErrUnknownKey] for an unknown key.
func (d defaultSettings) Get(_ context.Context, key string) (settings.Value, error) {
	def, err := d.registry.Lookup(key)
	if err != nil {
		return settings.Value{}, err //nolint:wrapcheck // The lookup names the key already.
	}

	return settings.Value{Text: def.Default, Def: def, Default: true}, nil
}

// List returns every setting at its default, in registry order.
//
// Parameters:
//   - _: the context, which the defaultSettings do not need.
//
// Returns:
//   - []settings.Value: the default values.
//   - error: always nil.
func (d defaultSettings) List(_ context.Context) ([]settings.Value, error) {
	defs := d.registry.Defs()
	values := make([]settings.Value, 0, len(defs))

	for _, def := range defs {
		values = append(values, settings.Value{Text: def.Default, Def: def, Default: true})
	}

	return values, nil
}
