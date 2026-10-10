// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package config

import (
	"context"
	"fmt"
	"io"

	"github.com/spf13/cobra"

	"github.com/nicholas-fedor/gofi/internal/ui/cli/flags/root"
	"github.com/nicholas-fedor/gofi/internal/ui/cli/settingscli"
)

// readAction is the body of a config subcommand that reads settings.
type readAction func(ctx context.Context, out io.Writer, cfg settingscli.Reader, args []string) error

// writeAction is the body of a config subcommand that changes settings.
type writeAction func(ctx context.Context, out io.Writer, cfg settingscli.Writer, args []string) error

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
			RunE:  reading(rootFlags, listAction),
		},
		&cobra.Command{
			Use:   "get KEY",
			Short: "Print a setting",
			Args:  cobra.ExactArgs(1),
			RunE:  reading(rootFlags, getAction),
		},
		&cobra.Command{
			Use:   "set KEY VALUE...",
			Short: "Change a setting. Lists take one value per argument",
			Args:  cobra.MinimumNArgs(1),
			RunE:  writing(rootFlags, setAction),
		},
		&cobra.Command{
			Use:   "reset [KEY]",
			Short: "Restore a setting, or every setting, to its default",
			Args:  cobra.MaximumNArgs(1),
			RunE:  writing(rootFlags, resetAction),
		},
		&cobra.Command{
			Use:   "export [FILE]",
			Short: "Write settings as TOML to FILE, or to standard output without one or for -",
			Args:  cobra.MaximumNArgs(1),
			RunE:  reading(rootFlags, exportAction),
		},
		&cobra.Command{
			Use:   "import FILE",
			Short: "Apply settings from a TOML file",
			Args:  cobra.ExactArgs(1),
			RunE:  writing(rootFlags, importAction),
		},
	)

	return cmd
}

// listAction prints every setting.
//
// Parameters:
//   - ctx: bounds the read.
//   - out: where the table goes.
//   - cfg: the settings.
//   - _: the arguments, which list takes none of.
//
// Returns:
//   - error: the read or print failure.
func listAction(ctx context.Context, out io.Writer, cfg settingscli.Reader, _ []string) error {
	return settingscli.List(ctx, out, cfg) //nolint:wrapcheck // The caller names the subcommand.
}

// getAction prints the setting named by args[0].
//
// Parameters:
//   - ctx: bounds the read.
//   - out: where the value goes.
//   - cfg: the settings.
//   - args: the key.
//
// Returns:
//   - error: the read or print failure.
func getAction(ctx context.Context, out io.Writer, cfg settingscli.Reader, args []string) error {
	return settingscli.Get(ctx, out, cfg, args[0]) //nolint:wrapcheck // The caller names the subcommand.
}

// setAction changes the setting named by args[0] to the remaining arguments.
//
// Parameters:
//   - ctx: bounds the write.
//   - out: where the confirmation goes.
//   - cfg: the settings.
//   - args: the key, then the value, one argument per path of a path list.
//
// Returns:
//   - error: the write or print failure.
func setAction(ctx context.Context, out io.Writer, cfg settingscli.Writer, args []string) error {
	return settingscli.Set(ctx, out, cfg, args[0], args[1:]) //nolint:wrapcheck // The caller names the subcommand.
}

// resetAction restores the setting named by args[0], or every setting, to its default.
//
// Parameters:
//   - ctx: bounds the reads and the write.
//   - out: where the changed settings go.
//   - cfg: the settings.
//   - args: the key, or none for every setting.
//
// Returns:
//   - error: the read, write or print failure.
func resetAction(ctx context.Context, out io.Writer, cfg settingscli.Writer, args []string) error {
	return settingscli.Reset(ctx, out, cfg, firstOr(args, "")) //nolint:wrapcheck // The caller names the subcommand.
}

// exportAction writes settings to the file named by args[0], or to standard output without one or
// for -.
//
// Parameters:
//   - ctx: bounds the read.
//   - out: where the TOML goes without a file.
//   - cfg: the settings.
//   - args: the file, or none for standard output.
//
// Returns:
//   - error: the read, write or file failure.
func exportAction(ctx context.Context, out io.Writer, cfg settingscli.Reader, args []string) error {
	return settingscli.Export(ctx, out, cfg, firstOr(args, "")) //nolint:wrapcheck // The caller names the subcommand.
}

// importAction applies settings from the file named by args[0].
//
// Parameters:
//   - ctx: bounds the reads and the write.
//   - out: where the report goes.
//   - cfg: the settings.
//   - args: the file.
//
// Returns:
//   - error: the file, read, write or print failure.
func importAction(ctx context.Context, out io.Writer, cfg settingscli.Writer, args []string) error {
	return settingscli.Import(ctx, out, cfg, args[0]) //nolint:wrapcheck // The caller names the subcommand.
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
		body := func(ctx context.Context, cfg settingscli.Reader) error {
			return run(ctx, cmd.OutOrStdout(), cfg, args)
		}

		err := settingscli.Read(cmd.Context(), rootFlags.DataDir, body)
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
		body := func(ctx context.Context, cfg settingscli.Writer) error {
			return run(ctx, cmd.OutOrStdout(), cfg, args)
		}

		err := settingscli.Write(cmd.Context(), rootFlags.DataDir, body)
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
