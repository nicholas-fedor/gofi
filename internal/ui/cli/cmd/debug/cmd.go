// Copyright (c) 2026 - Nicholas Fedor <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

// Package debug provides hidden commands for exercising gofi internals.
package debug

import (
	"github.com/spf13/cobra"

	"github.com/nicholas-fedor/gofi/internal/ui/cli/debugplay"
	debugFlags "github.com/nicholas-fedor/gofi/internal/ui/cli/flags/debug"
)

// NewCommand creates the hidden debug command and its subcommands.
func NewCommand() *cobra.Command {
	cmd := &cobra.Command{
		Use:    "debug",
		Short:  "Developer tools",
		Hidden: true,
		Args:   cobra.NoArgs,
	}

	cmd.AddCommand(newPlayCommand())

	return cmd
}

// newPlayCommand creates the debug play command.
func newPlayCommand() *cobra.Command {
	pflags := &debugFlags.PlayFlags{}

	cmd := &cobra.Command{
		Use:   "play FILE...",
		Short: "Play files without the TUI",
		Args:  cobra.MinimumNArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			return debugplay.Run(cmd.Context(), debugplay.Options{
				Out:        cmd.OutOrStdout(),
				Paths:      args,
				SampleRate: pflags.SampleRate,
			})
		},
	}

	pflags.Bind(cmd.Flags())

	return cmd
}
