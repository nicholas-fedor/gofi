// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package session

import (
	"context"
	"errors"
	"fmt"

	"github.com/nicholas-fedor/gofi/internal/dirs"
	"github.com/nicholas-fedor/gofi/internal/ipc"
	"github.com/nicholas-fedor/gofi/internal/session/instance"
	"github.com/nicholas-fedor/gofi/internal/settings"
	"github.com/nicholas-fedor/gofi/internal/store"
)

// Through runs a command that changes what a data directory keeps, with the running gofi or
// with a session of its own. While a gofi runs, the command goes through it over its socket.
// The running gofi then makes the change itself, as the one writer of its database. It shows
// the change at once. Otherwise the command opens a session of its own, which holds the
// instance lock while the command runs.
//
// Parameters:
//   - ctx: bounds connecting, opening and the command.
//   - dataDir: the data directory override, or "" for the default.
//   - remote: the service through the running gofi.
//   - local: the service of a session of the command's own.
//   - run: the command, with the service.
//
// Returns:
//   - error: the failures of the command and of closing what it ran with, joined, or the
//     connect or open failure, such as [instance.ErrAlreadyRunning] for a gofi that holds the
//     instance lock without answering on its socket.
func Through[S any](
	ctx context.Context, dataDir string,
	remote func(client *ipc.Client) S,
	local func(ctx context.Context, sess *Session) S,
	run func(ctx context.Context, svc S) error,
) error {
	client, err := Dial(ctx, dataDir)

	switch {
	case errors.Is(err, ipc.ErrNotRunning):
		sess, openErr := Open(ctx, dataDir)
		if openErr != nil {
			return openErr
		}

		return errors.Join(run(ctx, local(ctx, sess)), sess.Close())
	case err != nil:
		return err
	default:
		return errors.Join(run(ctx, remote(client)), client.Close())
	}
}

// Running runs a command that only a running gofi can carry out, such as one that controls
// playback. It gives the command a connection to the gofi running on the data directory.
//
// Parameters:
//   - ctx: bounds connecting and the command.
//   - dataDir: the data directory override, or "" for the default.
//   - fn: the command.
//
// Returns:
//   - error: [ipc.ErrNotRunning] when no gofi runs on the data directory, the connect failure,
//     or the failures of the command and of closing the connection, joined.
func Running(ctx context.Context, dataDir string, fn func(ctx context.Context, client *ipc.Client) error) error {
	client, err := Dial(ctx, dataDir)
	if err != nil {
		return err
	}

	return errors.Join(fn(ctx, client), client.Close())
}

// Dial connects to the gofi running on a data directory.
//
// Parameters:
//   - ctx: bounds connecting.
//   - dataDir: the data directory override, or "" for the default.
//
// Returns:
//   - *ipc.Client: the running gofi, which the caller closes.
//   - error: [ipc.ErrNotRunning] when no gofi runs, or the failure to find its socket or to
//     connect to a gofi that runs.
func Dial(ctx context.Context, dataDir string) (*ipc.Client, error) {
	resolved, err := dirs.Resolve(dataDir)
	if err != nil {
		return nil, fmt.Errorf("find socket: %w", err)
	}

	client, err := ipc.Dial(ctx, resolved.Socket())

	switch {
	case errors.Is(err, ipc.ErrNotRunning):
		return nil, err //nolint:wrapcheck // Callers check for it, and it says no gofi runs.
	case err != nil:
		return nil, fmt.Errorf("reach the running gofi: %w", err)
	default:
		return client, nil
	}
}

// LookUp runs a lookup with a session that reads the data directory before a command changes it.
// A command uses it to read what its question to the user is about.
//
// It reads alongside a running gofi without the instance lock. A database an older gofi wrote is
// upgraded first under the lock, as the command's change would upgrade it. While a gofi holds the
// lock over such a database, that gofi is the older one. The lookup then refuses as
// [OpenReadOnly] does.
//
// Parameters:
//   - ctx: bounds opening and the lookup.
//   - dataDir: the data directory override, or "" for the default.
//   - fn: the lookup.
//
// Returns:
//   - error: the failures of the lookup and of closing the session, joined,
//     [store.ErrSchemaOutdated] joined with the advice to start gofi while an older gofi runs, or
//     the open failure.
func LookUp(ctx context.Context, dataDir string, fn func(ctx context.Context, sess *Session) error) error {
	sess, err := OpenReadOnly(ctx, dataDir)
	if errors.Is(err, store.ErrSchemaOutdated) {
		var openErr error

		sess, openErr = Open(ctx, dataDir)

		switch {
		case openErr == nil:
			err = nil
		case !errors.Is(openErr, instance.ErrAlreadyRunning):
			err = openErr
		default:
			// An older gofi holds the lock, so the read-only open's refusal says what to do.
		}
	}

	if err != nil {
		return err
	}

	return errors.Join(fn(ctx, sess), sess.Close())
}

// ReadSettings runs a command with the settings of a data directory.
//
// While a gofi runs on the directory, the command reads the running gofi's settings over its
// socket. Otherwise the command reads the database, opened read-only without the instance lock.
// Without the lock, the read never blocks a gofi that starts meanwhile. When there is no database
// yet, the command reads the defaults. A database an older gofi wrote is refused, since only gofi
// itself upgrades it.
//
// Parameters:
//   - ctx: bounds connecting, opening and the command.
//   - dataDir: the data directory override, or "" for the default.
//   - fn: the command to run.
//
// Returns:
//   - error: the failures of the command and of closing what it read, joined,
//     [store.ErrSchemaOutdated] joined with the advice to start gofi, or the connect or open
//     failure.
func ReadSettings(ctx context.Context, dataDir string, fn func(ctx context.Context, cfg settings.Lister) error) error {
	client, err := Dial(ctx, dataDir)

	switch {
	case err == nil:
		return errors.Join(fn(ctx, settings.Remote{Client: client, Registry: settings.Builtin()}), client.Close())
	case !errors.Is(err, ipc.ErrNotRunning):
		return err
	default:
		// The database is read here, since there is no running gofi.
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
		return fmt.Errorf("open settings: %w (%w)", err, errNotUpgraded)
	case err != nil:
		return fmt.Errorf("open settings: %w", err)
	default:
		return errors.Join(fn(ctx, settings.New(db, settings.Builtin())), db.Close())
	}
}

// WriteSettings runs a command with the settings of a data directory to change, as [Through]
// runs a command. While a gofi runs on the directory, the command changes them through the
// running gofi, which writes each change itself and applies it at once. Otherwise the command
// changes them in the database, under the instance lock.
//
// Parameters:
//   - ctx: bounds connecting, opening and the command.
//   - dataDir: the data directory override, or "" for the default.
//   - fn: the command to run.
//
// Returns:
//   - error: the failures of the command and of closing what it changed, joined, or the connect
//     or open failure, such as for a gofi that holds the instance lock without answering on its
//     socket.
func WriteSettings(
	ctx context.Context, dataDir string, fn func(ctx context.Context, cfg settings.Service) error,
) error {
	return Through(ctx, dataDir,
		func(client *ipc.Client) settings.Service {
			return settings.Remote{Client: client, Registry: settings.Builtin()}
		},
		func(_ context.Context, sess *Session) settings.Service { return sess.Settings },
		fn,
	)
}
