// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package serve

import (
	"context"

	"github.com/spf13/cobra"

	"github.com/nicholas-fedor/gofi/internal/cli/flags/root"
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
		Long: "Run gofi in the background without the TUI.\n\n" +
			"Playback and scrobbling keep running, and the gofi commands control it. On Linux and macOS, gofi " +
			"run in a terminal opens the TUI on it. On Linux it also shows in the desktop's media controls and " +
			"system tray and shows notifications. The gofi systemd user service runs it where systemd runs the " +
			"session.\n\n" +
			"It runs until one of these stops it: gofi quit, Q in its TUI, Quit gofi in the tray, systemctl " +
			"--user stop gofi, or ctrl+c in the terminal it runs in.",
		Args: cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			return run(cmd.Context(), rootFlags.DataDir, rootFlags.Level())
		},
	}
}
