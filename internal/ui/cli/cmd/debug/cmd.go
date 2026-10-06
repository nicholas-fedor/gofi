// Copyright (c) 2026 - Nicholas Fedor <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

// Package debug provides hidden commands for exercising gofi internals.
package debug

import (
	"errors"

	"github.com/spf13/cobra"

	"github.com/nicholas-fedor/gofi/internal/session"
	"github.com/nicholas-fedor/gofi/internal/ui/cli/debugplay"
	debugFlags "github.com/nicholas-fedor/gofi/internal/ui/cli/flags/debug"
	rootFlags "github.com/nicholas-fedor/gofi/internal/ui/cli/flags/root"
)

// NewCommand creates the hidden debug command and its subcommands.
func NewCommand(root *rootFlags.RootFlags) *cobra.Command {
	cmd := &cobra.Command{
		Use:    "debug",
		Short:  "Developer tools",
		Hidden: true,
		Args:   cobra.NoArgs,
	}

	cmd.AddCommand(newPlayCommand(root))

	return cmd
}

// newPlayCommand creates the debug play command.
func newPlayCommand(root *rootFlags.RootFlags) *cobra.Command {
	pflags := &debugFlags.PlayFlags{}

	cmd := &cobra.Command{
		Use:   "play FILE...",
		Short: "Play files without the TUI",
		Args:  cobra.MinimumNArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			sess, err := session.Open(cmd.Context(), root.DataDir)
			if err != nil {
				return err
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
