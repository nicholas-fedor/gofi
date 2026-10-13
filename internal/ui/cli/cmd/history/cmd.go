// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package history

import (
	"errors"
	"fmt"
	"os"

	"github.com/spf13/cobra"

	"github.com/nicholas-fedor/gofi/internal/session"
	"github.com/nicholas-fedor/gofi/internal/ui/cli/flags/history"
	"github.com/nicholas-fedor/gofi/internal/ui/cli/flags/root"
	"github.com/nicholas-fedor/gofi/internal/ui/cli/historycli"
	"github.com/nicholas-fedor/gofi/internal/ui/cli/playlistcli"
)

// NewCommand returns the history command, which lists the plays from the database, alongside a
// running gofi or without one. While gofi runs, history clear goes through it over its socket.
//
// Parameters:
//   - rootFlags: the root flags, whose data directory names the session.
//
// Returns:
//   - *cobra.Command: the command.
func NewCommand(rootFlags *root.Flags) *cobra.Command {
	var flags history.Flags

	cmd := &cobra.Command{
		Use:   "history",
		Short: "List what you played recently, newest first",
		Long: "List what you played recently, newest first, with when each play started. A track, a podcast " +
			"episode or a station counts as played once you heard it for 30 seconds, or to its end when it is " +
			"shorter, once each time it starts. A station's play shows the title its stream named then. gofi " +
			"keeps the newest 10000 plays.",
		Example: "  gofi history\n  gofi history --limit 10",
		Args:    cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			sess, err := session.OpenReadOnly(cmd.Context(), rootFlags.DataDir)
			if err != nil {
				return fmt.Errorf("history: %w", err)
			}

			return errors.Join(historycli.List(cmd.Context(), cmd.OutOrStdout(), sess, flags.Limit), sess.Close())
		},
	}

	flags.Bind(cmd.Flags())
	cmd.AddCommand(clearCommand(rootFlags))

	return cmd
}

// clearCommand returns history clear.
//
// Parameters:
//   - rootFlags: the root flags.
//
// Returns:
//   - *cobra.Command: the command.
func clearCommand(rootFlags *root.Flags) *cobra.Command {
	var flags history.ClearFlags

	cmd := &cobra.Command{
		Use:   "clear",
		Short: "Delete every play from the history",
		Long: "Delete every play from the history, after asking on the terminal. --yes clears without asking, " +
			"and without a terminal to ask on, clear needs it.",
		Example: "  gofi history clear\n  gofi history clear --yes",
		Args:    cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			confirm := historycli.TerminalConfirm(os.Stdin, cmd.ErrOrStderr())
			if flags.Yes {
				confirm = playlistcli.Yes
			}

			return historycli.Clear(cmd.Context(), cmd.OutOrStdout(), rootFlags.DataDir, confirm)
		},
	}

	flags.Bind(cmd.Flags())

	return cmd
}
