// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package owner

import (
	"errors"
	"fmt"

	"github.com/spf13/cobra"

	"github.com/nicholas-fedor/gofi/internal/cli/flags/root"
	"github.com/nicholas-fedor/gofi/internal/session"
	"github.com/nicholas-fedor/gofi/internal/session/instance"
)

// Reading returns the run function of a command that only reads.
//
// It opens a read-only session for the length of the command. The session takes no instance lock,
// which lets the command work the same beside a running gofi.
//
// Parameters:
//   - rootFlags: the root flags, whose data directory selects the session.
//   - run: the command body, which runs with the session.
//
// Returns:
//   - func(*cobra.Command, []string) error: the run function, whose open failure includes the
//     command.
func Reading(
	rootFlags *root.Flags, run func(cmd *cobra.Command, args []string, sess *session.Session) error,
) func(*cobra.Command, []string) error {
	return func(cmd *cobra.Command, args []string) error {
		sess, err := session.OpenReadOnly(cmd.Context(), rootFlags.DataDir)
		if err != nil {
			return fmt.Errorf("%s: %w", name(cmd), err)
		}

		return errors.Join(run(cmd, args, sess), sess.Close())
	}
}

// Locking returns the run function of a command that holds the instance lock in a session of its
// own for its length.
//
// Such a command is one that keeps credentials, which only the command line handles.
//
// Parameters:
//   - rootFlags: the root flags, whose data directory selects the session.
//   - refusal: the error for a gofi that holds the lock, which says what to do instead, or nil for
//     the lock's own error.
//   - run: the command body, which runs with the session.
//
// Returns:
//   - func(*cobra.Command, []string) error: the run function, whose open failure is refusal or
//     names the command.
func Locking(
	rootFlags *root.Flags, refusal error, run func(cmd *cobra.Command, args []string, sess *session.Session) error,
) func(*cobra.Command, []string) error {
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

// name returns the name of the top command a command belongs to, such as playlist for gofi playlist
// show, with which the command's errors start.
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
