// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package cmd

import (
	"context"
	"os"

	"github.com/spf13/cobra"

	"github.com/nicholas-fedor/gofi/internal/cli/cmd/source"
	"github.com/nicholas-fedor/gofi/internal/cli/flags/root"
	"github.com/nicholas-fedor/gofi/internal/desktop/bus"
	"github.com/nicholas-fedor/gofi/internal/desktop/systemd"
	"github.com/nicholas-fedor/gofi/internal/logging"
	"github.com/nicholas-fedor/gofi/internal/scrobble"
	"github.com/nicholas-fedor/gofi/internal/session/attach"
)

// Player builds the player and runs it until the user quits or ctx is canceled. The root command
// calls it only when it runs without a subcommand and finds no gofi serve to open the TUI of, so
// the other commands never open audio or the TUI.
//
// Parameters:
//   - ctx: cancellation for the whole run.
//   - dataDir: replaces the data directory when not empty.
//   - logLevel: the lowest level written to the log file.
//
// Returns:
//   - error: the failure of the run.
type Player func(ctx context.Context, dataDir, logLevel string) error

// NewRootCmd creates the gofi root command with all subcommands registered.
//
// Parameters:
//   - sources: the kinds the source commands sign in with, and the yt-dlp they check.
//   - scrobbling: the scrobbling services the scrobble commands link and list.
//   - play: builds and runs the player when the root command runs without a subcommand.
//   - serve: builds and runs the player without the TUI, for gofi serve.
//
// Returns:
//   - The configured root command.
func NewRootCmd(sources source.Deps, scrobbling scrobble.Services, play, serve Player) *cobra.Command {
	rootCmd := &cobra.Command{
		Use:           "gofi",
		Short:         "Terminal music player",
		Long:          "gofi is a terminal music player for all your music sources.",
		Args:          cobra.NoArgs,
		SilenceUsage:  true,
		SilenceErrors: true,
	}

	flags := &root.Flags{}
	flags.Bind(rootCmd.PersistentFlags())

	rootCmd.PersistentPreRun = func(cmd *cobra.Command, _ []string) {
		flags.FromEnv(os.Getenv)
		logging.QuietStd(flags.Level(), cmd.ErrOrStderr())
	}

	// Without a subcommand, gofi opens the TUI of gofi serve when it runs or can be started.
	// Otherwise it runs a TUI of its own. Starting gofi serve reaches systemd on a session bus
	// connection that closes once the attach ends.
	rootCmd.RunE = func(cmd *cobra.Command, _ []string) error {
		desktop := bus.NewSession(bus.Connect)

		opened, err := attach.Open(cmd.Context(), flags.DataDir, systemd.NewUser(desktop), os.Stdin, os.Stdout)

		_ = desktop.Close()

		if opened || err != nil {
			return err //nolint:wrapcheck // attach says what failed.
		}

		return play(cmd.Context(), flags.DataDir, flags.Level())
	}

	registerCmds(rootCmd, flags, sources, scrobbling, serve)

	return rootCmd
}
