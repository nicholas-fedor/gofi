// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package owner

import (
	"context"
	"errors"
	"fmt"

	"github.com/spf13/cobra"

	"github.com/nicholas-fedor/gofi/internal/cli/flags/root"
	"github.com/nicholas-fedor/gofi/internal/dirs"
	"github.com/nicholas-fedor/gofi/internal/ipc"
	"github.com/nicholas-fedor/gofi/internal/session"
	"github.com/nicholas-fedor/gofi/internal/session/instance"
)

// Command is the body of a command that runs with a session.
type Command func(cmd *cobra.Command, args []string, sess *session.Session) error

// Reading returns the run function of a command that only reads. It opens a read-only session
// for the length of the command. The session takes no instance lock, so the command works the
// same beside a running gofi.
//
// Parameters:
//   - rootFlags: the root flags, whose data directory names the session.
//   - run: the command body.
//
// Returns:
//   - func(*cobra.Command, []string) error: the run function, whose open failure names the
//     command.
func Reading(rootFlags *root.Flags, run Command) func(*cobra.Command, []string) error {
	return func(cmd *cobra.Command, args []string) error {
		sess, err := session.OpenReadOnly(cmd.Context(), rootFlags.DataDir)
		if err != nil {
			return fmt.Errorf("%s: %w", name(cmd), err)
		}

		return errors.Join(run(cmd, args, sess), sess.Close())
	}
}

// Locking returns the run function of a command that holds the instance lock in a session of
// its own for its length. Such a command is one that keeps credentials, which only the command
// line handles.
//
// Parameters:
//   - rootFlags: the root flags, whose data directory names the session.
//   - refusal: the error for a gofi that holds the lock, which says what to do instead, or nil
//     for the lock's own error.
//   - run: the command body.
//
// Returns:
//   - func(*cobra.Command, []string) error: the run function, whose open failure is refusal or
//     names the command.
func Locking(rootFlags *root.Flags, refusal error, run Command) func(*cobra.Command, []string) error {
	return func(cmd *cobra.Command, args []string) error {
		sess, err := session.Open(cmd.Context(), rootFlags.DataDir)

		switch {
		case refusal != nil && errors.Is(err, instance.ErrAlreadyRunning):
			return refusal
		case err != nil:
			return fmt.Errorf("%s: %w", name(cmd), err)
		default:
			return errors.Join(run(cmd, args, sess), sess.Close())
		}
	}
}

// Through runs a command that changes what a data directory keeps with whatever owns the
// directory. While a gofi runs, the command goes through it over its socket. So the running gofi
// makes the change itself, as the one writer of its database. It shows the change at once.
// Otherwise the command opens a session of its own, which holds the instance lock while the
// command runs.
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
	local func(ctx context.Context, sess *session.Session) S,
	run func(ctx context.Context, svc S) error,
) error {
	client, err := Dial(ctx, dataDir)

	switch {
	case errors.Is(err, ipc.ErrNotRunning):
		sess, openErr := session.Open(ctx, dataDir)
		if openErr != nil {
			return openErr //nolint:wrapcheck // The session errors say what failed, such as already running.
		}

		return errors.Join(run(ctx, local(ctx, sess)), sess.Close())
	case err != nil:
		return err
	default:
		return errors.Join(run(ctx, remote(client)), client.Close())
	}
}

// Running runs a command that only a running gofi can carry out, such as one that controls
// playback. It runs the command with the gofi that owns the data directory.
//
// Parameters:
//   - ctx: bounds connecting and the command.
//   - dataDir: the data directory override, or "" for the default.
//   - fn: the command.
//
// Returns:
//   - error: [ipc.ErrNotRunning] when no gofi owns the data directory, the connect failure, or
//     the failures of the command and of closing the connection, joined.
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
//     reach a gofi that runs.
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

// name returns the name of the top command a command belongs to, such as playlist for gofi
// playlist show. The command's errors start with that name.
//
// Parameters:
//   - cmd: the command.
//
// Returns:
//   - string: the name.
func name(cmd *cobra.Command) string {
	for cmd.HasParent() && cmd.Parent().HasParent() {
		cmd = cmd.Parent()
	}

	return cmd.Name()
}
