// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package config

import (
	"context"
	"fmt"

	"github.com/spf13/cobra"

	"github.com/nicholas-fedor/gofi/internal/cli/flags/root"
	"github.com/nicholas-fedor/gofi/internal/session"
	"github.com/nicholas-fedor/gofi/internal/settings"
)

// NewCommand creates the config command and its subcommands.
//
// While gofi runs, they read and change its settings over its socket. gofi applies each change at
// once. Otherwise they read the database without the instance lock and change it under the lock.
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

	reading, writing := withSettings(rootFlags, session.ReadSettings), withSettings(rootFlags, session.WriteSettings)

	cmd.AddCommand(
		&cobra.Command{
			Use:   "list",
			Short: "List every setting",
			Args:  cobra.NoArgs,
			RunE: reading(func(cmd *cobra.Command, _ []string, cfg settings.Lister) error {
				return listSettings(cmd.Context(), cmd.OutOrStdout(), cfg)
			}),
		},
		&cobra.Command{
			Use:   "get KEY",
			Short: "Print a setting",
			Args:  cobra.ExactArgs(1),
			RunE: reading(func(cmd *cobra.Command, args []string, cfg settings.Lister) error {
				return getSetting(cmd.Context(), cmd.OutOrStdout(), cfg, args[0])
			}),
		},
		setCommand(writing(func(cmd *cobra.Command, args []string, cfg settings.Service) error {
			return setSetting(cmd.Context(), cmd.OutOrStdout(), cfg, args[0], args[1:])
		})),
		&cobra.Command{
			Use:   "reset [KEY]",
			Short: "Restore a setting, or every setting, to its default",
			Args:  cobra.MaximumNArgs(1),
			RunE: writing(func(cmd *cobra.Command, args []string, cfg settings.Service) error {
				return resetSettings(cmd.Context(), cmd.OutOrStdout(), cfg, firstOr(args, ""))
			}),
		},
		&cobra.Command{
			Use:   "export [FILE]",
			Short: "Write the settings as TOML to FILE, or to standard output",
			Long:  "Write every setting as TOML to FILE. Without FILE, or with -, the TOML goes to standard output.",
			Args:  cobra.MaximumNArgs(1),
			RunE: reading(func(cmd *cobra.Command, args []string, cfg settings.Lister) error {
				return exportSettings(cmd.Context(), cmd.OutOrStdout(), cfg, firstOr(args, ""))
			}),
		},
		&cobra.Command{
			Use:   "import FILE",
			Short: "Apply settings from a TOML file",
			Args:  cobra.ExactArgs(1),
			RunE: writing(func(cmd *cobra.Command, args []string, cfg settings.Service) error {
				return importSettings(cmd.Context(), cmd.OutOrStdout(), cfg, args[0])
			}),
		},
	)

	return cmd
}

// setCommand returns config set, which runs run.
//
// Parameters:
//   - run: the run function, which changes the setting.
//
// Returns:
//   - *cobra.Command: the command.
func setCommand(run func(cmd *cobra.Command, args []string) error) *cobra.Command {
	return &cobra.Command{
		Use:   "set KEY VALUE...",
		Short: "Change a setting",
		Long: "Change a setting. A list, such as local.paths, takes one value per argument. A negative number " +
			"needs -- before it.",
		Example: "  gofi config set audio.replaygain album\n" +
			"  gofi config set local.paths ~/Music /mnt/music\n" +
			"  gofi config set audio.replaygain_preamp -- -3",
		Args: cobra.MinimumNArgs(1),
		RunE: run,
	}
}

// withSettings returns what builds the run function of a subcommand whose body runs with the
// settings reach hands it.
//
// The run function's failure includes the subcommand's name.
//
// Parameters:
//   - rootFlags: the root flags, whose data directory names the settings.
//   - reach: hands the settings to the body, such as [session.ReadSettings] for the subcommands
//     that read them or [session.WriteSettings] for those that change them.
//
// Returns:
//   - func(run) func(*cobra.Command, []string) error: builds a subcommand's RunE from its body.
func withSettings[Cfg any](
	rootFlags *root.Flags,
	reach func(ctx context.Context, dataDir string, fn func(ctx context.Context, cfg Cfg) error) error,
) func(run func(cmd *cobra.Command, args []string, cfg Cfg) error) func(*cobra.Command, []string) error {
	return func(run func(cmd *cobra.Command, args []string, cfg Cfg) error) func(*cobra.Command, []string) error {
		return func(cmd *cobra.Command, args []string) error {
			body := func(_ context.Context, cfg Cfg) error {
				return run(cmd, args, cfg)
			}

			err := reach(cmd.Context(), rootFlags.DataDir, body)
			if err != nil {
				return fmt.Errorf("config %s: %w", cmd.Name(), err)
			}

			return nil
		}
	}
}

// firstOr returns the first argument, or a fallback when there are no arguments.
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
