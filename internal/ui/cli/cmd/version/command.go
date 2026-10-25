// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package version

import (
	"fmt"

	"github.com/spf13/cobra"

	"github.com/nicholas-fedor/gofi/internal/build"
	"github.com/nicholas-fedor/gofi/internal/ui/cli/flags/version"
)

// NewCommand creates the version command.
func NewCommand() *cobra.Command {
	vflags := &version.Flags{}

	cmd := &cobra.Command{
		Use:   "version",
		Short: "Print application version",
		Long: `Display the current version of gofi, including commit SHA and build details
if available.

The default output is a single line with name and version.
Use --verbose for multi-line detailed output, or --json for structured data.`,
		Args: cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			return handleVersionOutput(cmd, vflags)
		},
	}

	vflags.Bind(cmd.Flags())

	return cmd
}

// handleVersionOutput prints the binary's description in the form the flags choose.
func handleVersionOutput(cmd *cobra.Command, vflags *version.Flags) error {
	err := selectPrinter(vflags)(cmd.OutOrStdout(), build.Read())
	if err != nil {
		return fmt.Errorf("print version: %w", err)
	}

	return nil
}

// selectPrinter returns the printer matching the flags. JSON takes precedence over verbose output.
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
