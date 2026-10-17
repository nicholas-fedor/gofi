// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package debug

import (
	"errors"
	"fmt"

	"github.com/spf13/cobra"

	"github.com/nicholas-fedor/gofi/internal/session"
	debugflags "github.com/nicholas-fedor/gofi/internal/ui/cli/flags/debug"
	"github.com/nicholas-fedor/gofi/internal/ui/cli/flags/root"
)

// NewCommand returns the hidden debug command, whose subcommands exercise gofi's internals.
//
// Parameters:
//   - rootFlags: the root flags, whose data directory names the session.
//
// Returns:
//   - *cobra.Command: the command.
func NewCommand(rootFlags *root.Flags) *cobra.Command {
	cmd := &cobra.Command{
		Use:    "debug",
		Short:  "Developer tools",
		Hidden: true,
		Args:   cobra.NoArgs,
	}

	cmd.AddCommand(playCommand(rootFlags))

	return cmd
}

// playCommand returns debug play. It holds the instance lock in a session of its own, which
// supplies the output rate setting.
//
// Parameters:
//   - rootFlags: the root flags.
//
// Returns:
//   - *cobra.Command: the command.
func playCommand(rootFlags *root.Flags) *cobra.Command {
	var playFlags debugflags.PlayFlags

	cmd := &cobra.Command{
		Use:   "play FILE...",
		Short: "Play files without the TUI",
		Args:  cobra.MinimumNArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			sess, err := session.Open(cmd.Context(), rootFlags.DataDir)
			if err != nil {
				return fmt.Errorf("debug play: %w", err)
			}

			err = playFiles(cmd.Context(), playOptions{
				Out:        cmd.OutOrStdout(),
				Paths:      args,
				SampleRate: playFlags.SampleRate,
				Settings:   sess.Settings,
			})

			return errors.Join(err, sess.Close())
		},
	}

	playFlags.Bind(cmd.Flags())

	return cmd
}
