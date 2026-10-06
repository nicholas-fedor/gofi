// Copyright (c) 2026 - Nicholas Fedor <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

// Package config provides the CLI commands that read and change settings.
package config

import (
	"context"
	"errors"

	"github.com/spf13/cobra"

	"github.com/nicholas-fedor/gofi/internal/session"
	"github.com/nicholas-fedor/gofi/internal/settings"
	rootFlags "github.com/nicholas-fedor/gofi/internal/ui/cli/flags/root"
	"github.com/nicholas-fedor/gofi/internal/ui/cli/settingscli"
)

// action is a config subcommand body that runs with open settings.
type action func(ctx context.Context, cmd *cobra.Command, s *settings.Settings, args []string) error

// NewCommand creates the config command and its subcommands.
func NewCommand(root *rootFlags.RootFlags) *cobra.Command {
	cmd := &cobra.Command{
		Use:   "config",
		Short: "Read and change settings",
		Args:  cobra.NoArgs,
	}

	cmd.AddCommand(
		&cobra.Command{
			Use:   "list",
			Short: "List every setting",
			Args:  cobra.NoArgs,
			RunE: withSettings(root, func(ctx context.Context, cmd *cobra.Command,
				s *settings.Settings, _ []string,
			) error {
				return settingscli.List(ctx, cmd.OutOrStdout(), s)
			}),
		},
		&cobra.Command{
			Use:   "get KEY",
			Short: "Print a setting",
			Args:  cobra.ExactArgs(1),
			RunE: withSettings(root, func(ctx context.Context, cmd *cobra.Command,
				s *settings.Settings, args []string,
			) error {
				return settingscli.Get(ctx, cmd.OutOrStdout(), s, args[0])
			}),
		},
		&cobra.Command{
			Use:   "set KEY VALUE...",
			Short: "Change a setting. Lists take one value per argument",
			Args:  cobra.MinimumNArgs(1),
			RunE: withSettings(root, func(ctx context.Context, cmd *cobra.Command,
				s *settings.Settings, args []string,
			) error {
				return settingscli.Set(ctx, cmd.OutOrStdout(), s, args[0], args[1:])
			}),
		},
		&cobra.Command{
			Use:   "reset [KEY]",
			Short: "Restore a setting, or every setting, to its default",
			Args:  cobra.MaximumNArgs(1),
			RunE: withSettings(root, func(ctx context.Context, _ *cobra.Command,
				s *settings.Settings, args []string,
			) error {
				return s.Reset(ctx, firstOr(args, ""))
			}),
		},
		&cobra.Command{
			Use:   "export [FILE]",
			Short: "Write settings as TOML to FILE or standard output",
			Args:  cobra.MaximumNArgs(1),
			RunE: withSettings(root, func(ctx context.Context, cmd *cobra.Command,
				s *settings.Settings, args []string,
			) error {
				return settingscli.Export(ctx, cmd.OutOrStdout(), s, firstOr(args, ""))
			}),
		},
		&cobra.Command{
			Use:   "import FILE",
			Short: "Apply settings from a TOML file",
			Args:  cobra.ExactArgs(1),
			RunE: withSettings(root, func(ctx context.Context, cmd *cobra.Command,
				s *settings.Settings, args []string,
			) error {
				return settingscli.Import(ctx, cmd.OutOrStdout(), s, args[0])
			}),
		},
	)

	return cmd
}

// withSettings opens a session around run.
func withSettings(root *rootFlags.RootFlags, run action) func(*cobra.Command, []string) error {
	return func(cmd *cobra.Command, args []string) error {
		sess, err := session.Open(cmd.Context(), root.DataDir)
		if err != nil {
			return err
		}

		return errors.Join(run(cmd.Context(), cmd, sess.Settings, args), sess.Close())
	}
}

// firstOr returns args[0], or fallback when args is empty.
func firstOr(args []string, fallback string) string {
	if len(args) == 0 {
		return fallback
	}

	return args[0]
}
