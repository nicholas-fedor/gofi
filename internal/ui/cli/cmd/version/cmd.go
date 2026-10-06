// Copyright (c) 2026 - Nicholas Fedor <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

// Package version provides the CLI command to display application version.
package version

import (
	"fmt"
	"io"

	"github.com/spf13/cobra"

	"github.com/nicholas-fedor/gofi/internal/app/metadata"
	versionFlags "github.com/nicholas-fedor/gofi/internal/ui/cli/flags/version"
)

// NewCommand creates the version command.
func NewCommand() *cobra.Command {
	vflags := &versionFlags.VersionFlags{}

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

// handleVersionOutput dispatches to the appropriate Print* function based on flags.
func handleVersionOutput(cmd *cobra.Command, vflags *versionFlags.VersionFlags) error {
	err := selectPrinter(vflags)(cmd.OutOrStdout())
	if err != nil {
		return fmt.Errorf("print version: %w", err)
	}

	return nil
}

// selectPrinter returns the metadata print function matching the flags.
// JSON takes precedence over verbose output.
func selectPrinter(vflags *versionFlags.VersionFlags) func(io.Writer) error {
	switch {
	case vflags.JSON:
		return metadata.PrintJSON
	case vflags.Verbose:
		return metadata.PrintVerbose
	default:
		return metadata.PrintDefault
	}
}
