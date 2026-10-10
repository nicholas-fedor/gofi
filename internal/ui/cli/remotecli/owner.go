// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package remotecli

import (
	"context"
	"errors"
	"fmt"

	"github.com/nicholas-fedor/gofi/internal/dirs"
	"github.com/nicholas-fedor/gofi/internal/ipc"
	"github.com/nicholas-fedor/gofi/internal/session"
)

// WithOwner runs a command that changes what a data directory keeps with whatever owns the
// directory. While a gofi runs, the command goes through it over its socket, so the running gofi
// makes the change itself, as the one writer of its database, and shows it at once. Otherwise the
// command opens a session of its own, which holds the instance lock while the command runs.
//
// Parameters:
//   - ctx: bounds connecting, opening and the command.
//   - dataDir: the data directory override, or "" for the default.
//   - running: the command, with the running gofi.
//   - alone: the command, with a session of its own.
//
// Returns:
//   - error: the failures of the command and of closing what it ran with, joined, or the
//     connect or open failure, such as [instance.ErrAlreadyRunning] for a gofi that holds the
//     instance lock without answering on its socket.
func WithOwner(
	ctx context.Context, dataDir string,
	running func(ctx context.Context, client *ipc.Client) error,
	alone func(ctx context.Context, sess *session.Session) error,
) error {
	resolved, err := dirs.Resolve(dataDir)
	if err != nil {
		return fmt.Errorf("find socket: %w", err)
	}

	client, err := ipc.Dial(ctx, resolved.Socket())

	switch {
	case errors.Is(err, ipc.ErrNotRunning):
		sess, openErr := session.Open(ctx, dataDir)
		if openErr != nil {
			return openErr //nolint:wrapcheck // The session errors say what failed, such as already running.
		}

		return errors.Join(alone(ctx, sess), sess.Close())
	case err != nil:
		return fmt.Errorf("reach the running gofi: %w", err)
	default:
		return errors.Join(running(ctx, client), client.Close())
	}
}
