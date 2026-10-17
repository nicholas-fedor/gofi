// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package cmd

import (
	"github.com/spf13/cobra"

	"github.com/nicholas-fedor/gofi/internal/logging"
	"github.com/nicholas-fedor/gofi/internal/sources/accounts"
	"github.com/nicholas-fedor/gofi/internal/ui/cli/flags/root"
	"github.com/nicholas-fedor/gofi/internal/ui/tui"
)

// NewRootCmd creates the gofi root command with all subcommands registered.
//
// Parameters:
//   - connector: builds the music servers of the user's accounts, for the TUI and source test.
//
// Returns:
//   - The configured root command.
func NewRootCmd(connector accounts.Connector) *cobra.Command {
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
		logging.QuietStd(flags.Level(), cmd.ErrOrStderr())
	}

	rootCmd.RunE = func(cmd *cobra.Command, _ []string) error {
		return tui.Run(
			cmd.Context(),
			tui.RunOptions{DataDir: flags.DataDir, LogLevel: flags.Level(), Connector: connector},
		)
	}

	registerCmds(rootCmd, flags, connector)

	return rootCmd
}
