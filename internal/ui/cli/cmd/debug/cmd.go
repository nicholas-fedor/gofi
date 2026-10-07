// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

// Package debug provides hidden commands for exercising gofi internals.
package debug

import (
	"errors"
	"fmt"

	"github.com/spf13/cobra"

	"github.com/nicholas-fedor/gofi/internal/session"
	"github.com/nicholas-fedor/gofi/internal/ui/cli/debugplay"
	"github.com/nicholas-fedor/gofi/internal/ui/cli/flags/debug"
	"github.com/nicholas-fedor/gofi/internal/ui/cli/flags/root"
)

// NewCommand creates the hidden debug command and its subcommands.
func NewCommand(rootFlags *root.Flags) *cobra.Command {
	cmd := &cobra.Command{
		Use:    "debug",
		Short:  "Developer tools",
		Hidden: true,
		Args:   cobra.NoArgs,
	}

	cmd.AddCommand(newPlayCommand(rootFlags))

	return cmd
}

// newPlayCommand creates the debug play command.
func newPlayCommand(rootFlags *root.Flags) *cobra.Command {
	pflags := &debug.PlayFlags{}

	cmd := &cobra.Command{
		Use:   "play FILE...",
		Short: "Play files without the TUI",
		Args:  cobra.MinimumNArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			sess, err := session.Open(cmd.Context(), rootFlags.DataDir)
			if err != nil {
				return fmt.Errorf("debug play: %w", err)
			}

			err = debugplay.Run(cmd.Context(), debugplay.Options{
				Out:        cmd.OutOrStdout(),
				Paths:      args,
				SampleRate: pflags.SampleRate,
				Settings:   sess.Settings,
			})

			return errors.Join(err, sess.Close())
		},
	}

	pflags.Bind(cmd.Flags())

	return cmd
}
