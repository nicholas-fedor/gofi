// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package auth

import (
	"os"

	"github.com/spf13/cobra"

	"github.com/nicholas-fedor/gofi/internal/secrets"
	"github.com/nicholas-fedor/gofi/internal/session"
	"github.com/nicholas-fedor/gofi/internal/ui/cli/flags/auth"
	"github.com/nicholas-fedor/gofi/internal/ui/cli/flags/root"
	"github.com/nicholas-fedor/gofi/internal/ui/cli/owner"
)

// NewCommand returns the auth command.
//
// Parameters:
//   - rootFlags: the root flags, whose data directory names the session.
//
// Returns:
//   - *cobra.Command: the command.
func NewCommand(rootFlags *root.Flags) *cobra.Command {
	cmd := &cobra.Command{
		Use:   "auth",
		Short: "Set up and check where credentials are stored",
		Args:  cobra.NoArgs,
	}

	cmd.AddCommand(initCommand(rootFlags), statusCommand(rootFlags))

	return cmd
}

// initCommand returns auth init, which holds the instance lock while it chooses the store.
//
// Parameters:
//   - rootFlags: the root flags.
//
// Returns:
//   - *cobra.Command: the command.
func initCommand(rootFlags *root.Flags) *cobra.Command {
	var initFlags auth.InitFlags

	cmd := &cobra.Command{
		Use:   "init",
		Short: "Choose the OS keyring or an encrypted file for credentials",
		Args:  cobra.NoArgs,
		RunE: owner.Locking(rootFlags, nil, func(cmd *cobra.Command, _ []string, sess *session.Session) error {
			return chooseBackend(cmd.Context(), cmd.OutOrStdout(), sess, initFlags.Backend, &stores{
				keyring: secrets.NewKeyring(secrets.DefaultTimeout),
				ask:     secrets.TerminalAsker(os.Stdin, cmd.ErrOrStderr()),
				file:    secrets.FileOptions{WorkFactor: 0},
			})
		}),
	}

	initFlags.Bind(cmd.Flags())

	return cmd
}

// statusCommand returns auth status, which reads alongside a running gofi.
//
// Parameters:
//   - rootFlags: the root flags.
//
// Returns:
//   - *cobra.Command: the command.
func statusCommand(rootFlags *root.Flags) *cobra.Command {
	return &cobra.Command{
		Use:   "status",
		Short: "Show where credentials are stored and whether that store works",
		Args:  cobra.NoArgs,
		RunE: owner.Reading(rootFlags, func(cmd *cobra.Command, _ []string, sess *session.Session) error {
			return showStatus(cmd.Context(), cmd.OutOrStdout(), sess, secrets.NewKeyring(secrets.DefaultTimeout))
		}),
	}
}
