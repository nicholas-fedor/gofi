// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package serve

import (
	"context"

	"github.com/spf13/cobra"

	"github.com/nicholas-fedor/gofi/internal/ui/cli/flags/root"
)

// Service builds the player and runs it without the TUI until ctx is canceled.
//
// Parameters:
//   - ctx: cancellation for the whole run, such as the stop signal.
//   - dataDir: replaces the data directory when not empty.
//   - logLevel: the lowest level written to the log file.
//
// Returns:
//   - error: the failure of the run.
type Service func(ctx context.Context, dataDir, logLevel string) error

// NewCommand creates the serve command.
//
// Parameters:
//   - rootFlags: the root flags, with the data directory and the log level.
//   - run: builds and runs the player without the TUI.
//
// Returns:
//   - *cobra.Command: the serve command.
func NewCommand(rootFlags *root.Flags, run Service) *cobra.Command {
	return &cobra.Command{
		Use:   "serve",
		Short: "Run gofi in the background without the TUI",
		Long: `Run gofi in the background without the TUI, as the gofi systemd user service does.

Playback, the media controls, notifications and scrobbling keep running, and the gofi commands
control it. It runs until it is stopped, such as with systemctl --user stop gofi.`,
		Args: cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			return run(cmd.Context(), rootFlags.DataDir, rootFlags.Level())
		},
	}
}
