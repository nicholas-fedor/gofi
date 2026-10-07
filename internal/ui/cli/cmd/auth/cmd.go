// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package auth

import (
	"errors"
	"fmt"
	"os"

	"github.com/spf13/cobra"

	"github.com/nicholas-fedor/gofi/internal/secrets"
	"github.com/nicholas-fedor/gofi/internal/session"
	"github.com/nicholas-fedor/gofi/internal/ui/cli/authcli"
	"github.com/nicholas-fedor/gofi/internal/ui/cli/flags/auth"
	"github.com/nicholas-fedor/gofi/internal/ui/cli/flags/root"
)

// NewCommand returns the auth command.
//
// Parameters:
//   - rootFlags: the root flags, whose data directory names the session.
//
// Returns:
//   - *cobra.Command: the command.
func NewCommand(rootFlags *root.Flags) *cobra.Command {
	var initFlags auth.InitFlags

	cmd := &cobra.Command{
		Use:   "auth",
		Short: "Set up and check where credentials are stored",
		Args:  cobra.NoArgs,
	}

	initCmd := &cobra.Command{
		Use:   "init",
		Short: "Choose the OS keyring or an encrypted file for credentials",
		Args:  cobra.NoArgs,
		RunE: withSession(rootFlags, func(cmd *cobra.Command, sess *session.Session) error {
			return authcli.Init(cmd.Context(), cmd.OutOrStdout(), sess, initFlags.Backend, &authcli.Options{
				Keyring: secrets.NewKeyring(secrets.DefaultTimeout),
				Ask:     authcli.TerminalAsker(os.Stdin, cmd.ErrOrStderr()),
				File:    secrets.FileOptions{WorkFactor: 0},
			})
		}),
	}

	initFlags.Bind(initCmd.Flags())

	cmd.AddCommand(
		initCmd,
		&cobra.Command{
			Use:   "status",
			Short: "Show where credentials are stored and whether that store works",
			Args:  cobra.NoArgs,
			RunE: withSession(rootFlags, func(cmd *cobra.Command, sess *session.Session) error {
				keyring := secrets.NewKeyring(secrets.DefaultTimeout)

				return authcli.Status(cmd.Context(), cmd.OutOrStdout(), sess, keyring)
			}),
		},
	)

	return cmd
}

// withSession opens the session for the length of one command.
//
// Parameters:
//   - rootFlags: the root flags.
//   - run: the command body.
//
// Returns:
//   - func(*cobra.Command, []string) error: the RunE function.
func withSession(
	rootFlags *root.Flags, run func(cmd *cobra.Command, sess *session.Session) error,
) func(*cobra.Command, []string) error {
	return func(cmd *cobra.Command, _ []string) error {
		sess, err := session.Open(cmd.Context(), rootFlags.DataDir)
		if err != nil {
			return fmt.Errorf("auth: %w", err)
		}

		return errors.Join(run(cmd, sess), sess.Close())
	}
}
