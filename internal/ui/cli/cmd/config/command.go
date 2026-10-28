// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package config

import (
	"context"
	"fmt"

	"github.com/spf13/cobra"

	"github.com/nicholas-fedor/gofi/internal/settings"
	"github.com/nicholas-fedor/gofi/internal/ui/cli/flags/root"
	"github.com/nicholas-fedor/gofi/internal/ui/cli/owner"
)

// readAction is the body of a config subcommand that reads settings.
type readAction func(cmd *cobra.Command, args []string, cfg settings.Lister) error

// writeAction is the body of a config subcommand that changes settings.
type writeAction func(cmd *cobra.Command, args []string, cfg settings.Service) error

// NewCommand creates the config command and its subcommands. While gofi runs, they read and
// change its settings over its socket, and it applies each change at once. Otherwise they read
// the database without the instance lock and change it under the lock.
//
// Parameters:
//   - rootFlags: the root flags, whose data directory names the settings.
//
// Returns:
//   - *cobra.Command: the config command.
func NewCommand(rootFlags *root.Flags) *cobra.Command {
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
			RunE: reading(rootFlags, func(cmd *cobra.Command, _ []string, cfg settings.Lister) error {
				return listSettings(cmd.Context(), cmd.OutOrStdout(), cfg)
			}),
		},
		&cobra.Command{
			Use:   "get KEY",
			Short: "Print a setting",
			Args:  cobra.ExactArgs(1),
			RunE: reading(rootFlags, func(cmd *cobra.Command, args []string, cfg settings.Lister) error {
				return getSetting(cmd.Context(), cmd.OutOrStdout(), cfg, args[0])
			}),
		},
		&cobra.Command{
			Use:   "set KEY VALUE...",
			Short: "Change a setting. Lists take one value per argument",
			Args:  cobra.MinimumNArgs(1),
			RunE: writing(rootFlags, func(cmd *cobra.Command, args []string, cfg settings.Service) error {
				return setSetting(cmd.Context(), cmd.OutOrStdout(), cfg, args[0], args[1:])
			}),
		},
		&cobra.Command{
			Use:   "reset [KEY]",
			Short: "Restore a setting, or every setting, to its default",
			Args:  cobra.MaximumNArgs(1),
			RunE: writing(rootFlags, func(cmd *cobra.Command, args []string, cfg settings.Service) error {
				return resetSettings(cmd.Context(), cmd.OutOrStdout(), cfg, firstOr(args, ""))
			}),
		},
		&cobra.Command{
			Use:   "export [FILE]",
			Short: "Write settings as TOML to FILE, or to standard output without one or for -",
			Args:  cobra.MaximumNArgs(1),
			RunE: reading(rootFlags, func(cmd *cobra.Command, args []string, cfg settings.Lister) error {
				return exportSettings(cmd.Context(), cmd.OutOrStdout(), cfg, firstOr(args, ""))
			}),
		},
		&cobra.Command{
			Use:   "import FILE",
			Short: "Apply settings from a TOML file",
			Args:  cobra.ExactArgs(1),
			RunE: writing(rootFlags, func(cmd *cobra.Command, args []string, cfg settings.Service) error {
				return importSettings(cmd.Context(), cmd.OutOrStdout(), cfg, args[0])
			}),
		},
	)

	return cmd
}

// reading runs a subcommand that reads settings, naming the subcommand in its failure.
//
// Parameters:
//   - rootFlags: the root flags, whose data directory names the settings.
//   - run: the subcommand's body.
//
// Returns:
//   - func(*cobra.Command, []string) error: the subcommand's RunE.
func reading(rootFlags *root.Flags, run readAction) func(*cobra.Command, []string) error {
	return func(cmd *cobra.Command, args []string) error {
		body := func(_ context.Context, cfg settings.Lister) error {
			return run(cmd, args, cfg)
		}

		err := owner.ReadSettings(cmd.Context(), rootFlags.DataDir, body)
		if err != nil {
			return fmt.Errorf("config %s: %w", cmd.Name(), err)
		}

		return nil
	}
}

// writing runs a subcommand that changes settings, naming the subcommand in its failure.
//
// Parameters:
//   - rootFlags: the root flags, whose data directory names the settings.
//   - run: the subcommand's body.
//
// Returns:
//   - func(*cobra.Command, []string) error: the subcommand's RunE.
func writing(rootFlags *root.Flags, run writeAction) func(*cobra.Command, []string) error {
	return func(cmd *cobra.Command, args []string) error {
		body := func(_ context.Context, cfg settings.Service) error {
			return run(cmd, args, cfg)
		}

		err := owner.WriteSettings(cmd.Context(), rootFlags.DataDir, body)
		if err != nil {
			return fmt.Errorf("config %s: %w", cmd.Name(), err)
		}

		return nil
	}
}

// firstOr returns args[0], or fallback when args is empty.
//
// Parameters:
//   - args: the arguments.
//   - fallback: the value without arguments.
//
// Returns:
//   - string: the first argument, or fallback.
func firstOr(args []string, fallback string) string {
	if len(args) == 0 {
		return fallback
	}

	return args[0]
}
