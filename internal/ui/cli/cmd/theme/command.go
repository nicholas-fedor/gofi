// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package theme

import (
	"github.com/spf13/cobra"

	"github.com/nicholas-fedor/gofi/internal/ui/cli/flags/root"
	themeflags "github.com/nicholas-fedor/gofi/internal/ui/cli/flags/theme"
)

// exportArgs is the most arguments theme export takes: the theme and the file.
const exportArgs = 2

// NewCommand returns the theme command. Its subcommands read and write the themes directory
// only, so they open no session and take no lock.
//
// Parameters:
//   - rootFlags: the root flags, whose data directory resolves gofi's directories.
//
// Returns:
//   - *cobra.Command: the command.
func NewCommand(rootFlags *root.Flags) *cobra.Command {
	cmd := &cobra.Command{
		Use:   "theme",
		Short: "Import and export themes",
		Args:  cobra.NoArgs,
	}

	cmd.AddCommand(importCommand(rootFlags), exportCommand(rootFlags))

	return cmd
}

// importCommand returns theme import.
//
// Parameters:
//   - rootFlags: the root flags.
//
// Returns:
//   - *cobra.Command: the command.
func importCommand(rootFlags *root.Flags) *cobra.Command {
	var importFlags themeflags.ImportFlags

	cmd := &cobra.Command{
		Use:   "import PATH",
		Short: "Import a gofi, Ghostty, base16 or base24 theme",
		Example: `  gofi theme import ~/.config/ghostty/themes/rose-pine-moon
  gofi theme import tomorrow-night.yaml --keep-original`,
		Args: cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			themesDir, err := themesDir(rootFlags)
			if err != nil {
				return err
			}

			return importTheme(cmd.OutOrStdout(), cmd.ErrOrStderr(), themesDir, args[0], &importFlags)
		},
	}

	importFlags.Bind(cmd.Flags())

	return cmd
}

// exportCommand returns theme export.
//
// Parameters:
//   - rootFlags: the root flags.
//
// Returns:
//   - *cobra.Command: the command.
func exportCommand(rootFlags *root.Flags) *cobra.Command {
	return &cobra.Command{
		Use:   "export NAME [PATH]",
		Short: "Write a theme as gofi TOML, to PATH or to standard output",
		Example: `  gofi theme export catppuccin-mocha
  gofi theme export rose-pine-moon-2 ~/rose.toml`,
		Args: cobra.RangeArgs(1, exportArgs),
		RunE: func(cmd *cobra.Command, args []string) error {
			themesDir, err := themesDir(rootFlags)
			if err != nil {
				return err
			}

			path := ""
			if len(args) == exportArgs {
				path = args[1]
			}

			return exportTheme(cmd.OutOrStdout(), cmd.ErrOrStderr(), themesDir, args[0], path)
		},
	}
}
