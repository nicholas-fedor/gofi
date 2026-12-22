// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package version

import (
	"fmt"

	"github.com/spf13/cobra"

	"github.com/nicholas-fedor/gofi/internal/build"
	"github.com/nicholas-fedor/gofi/internal/cli/flags/version"
)

// NewCommand creates the version command.
//
// Returns:
//   - *cobra.Command: the command.
func NewCommand() *cobra.Command {
	vflags := &version.Flags{}

	cmd := &cobra.Command{
		Use:   "version",
		Short: "Print gofi's version",
		Long:  "Print gofi's version. --verbose adds the build details. --json prints them as JSON.",
		Args:  cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			return handleVersionOutput(cmd, vflags)
		},
	}

	vflags.Bind(cmd.Flags())

	return cmd
}

// handleVersionOutput prints the binary's description in the form the flags choose.
//
// Parameters:
//   - cmd: the command, whose output is written to.
//   - vflags: the parsed flags.
//
// Returns:
//   - error: the write failure.
func handleVersionOutput(cmd *cobra.Command, vflags *version.Flags) error {
	err := selectPrinter(vflags)(cmd.OutOrStdout(), build.Read())
	if err != nil {
		return fmt.Errorf("print version: %w", err)
	}

	return nil
}

// selectPrinter returns the printer matching the flags, of which JSON takes precedence over verbose
// output.
//
// Parameters:
//   - vflags: the parsed flags.
//
// Returns:
//   - printer: the printer.
func selectPrinter(vflags *version.Flags) printer {
	switch {
	case vflags.JSON:
		return printJSON
	case vflags.Verbose:
		return printVerbose
	default:
		return printDefault
	}
}
