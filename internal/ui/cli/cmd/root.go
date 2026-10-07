// Copyright (c) 2026 - Nicholas Fedor <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

// Package cmd provides the root command and CLI command registration.
package cmd

import (
	"github.com/spf13/cobra"

	rootFlags "github.com/nicholas-fedor/gofi/internal/ui/cli/flags/root"
	"github.com/nicholas-fedor/gofi/internal/ui/tui"
)

// NewRootCmd creates the gofi root command with all subcommands registered.
//
// Returns:
//   - The configured root command.
func NewRootCmd() *cobra.Command {
	rootCmd := &cobra.Command{
		Use:           "gofi",
		Short:         "Terminal music player",
		Long:          "gofi is a terminal music player for all your music sources.",
		Args:          cobra.NoArgs,
		SilenceUsage:  true,
		SilenceErrors: true,
	}

	flags := &rootFlags.RootFlags{}
	flags.Bind(rootCmd.PersistentFlags())

	rootCmd.RunE = func(cmd *cobra.Command, _ []string) error {
		return tui.Run(
			cmd.Context(),
			tui.RunOptions{DataDir: flags.DataDir, LogLevel: flags.LogLevel},
		)
	}

	registerCmds(rootCmd, flags)

	return rootCmd
}
