// Copyright (c) 2026 - Nicholas Fedor <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

// Package cmd provides the root command and CLI command registration.
package cmd

import (
	"fmt"

	"github.com/spf13/cobra"

	rootFlags "github.com/nicholas-fedor/gofi/internal/ui/cli/flags/root"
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
		RunE:          runRoot,
	}

	rf := &rootFlags.RootFlags{}
	rf.Bind(rootCmd.PersistentFlags())

	registerCmds(rootCmd, rf)

	return rootCmd
}

// runRoot shows help until the TUI exists.
func runRoot(cmd *cobra.Command, _ []string) error {
	err := cmd.Help()
	if err != nil {
		return fmt.Errorf("show help: %w", err)
	}

	return nil
}
