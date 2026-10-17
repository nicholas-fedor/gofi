// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package library

import (
	"strings"

	"github.com/spf13/cobra"

	"github.com/nicholas-fedor/gofi/internal/session"
	"github.com/nicholas-fedor/gofi/internal/ui/cli/flags/root"
	"github.com/nicholas-fedor/gofi/internal/ui/cli/owner"
)

// NewCommand returns the library command.
//
// Parameters:
//   - rootFlags: the root flags, whose data directory names the session.
//
// Returns:
//   - *cobra.Command: the command.
func NewCommand(rootFlags *root.Flags) *cobra.Command {
	cmd := &cobra.Command{
		Use:   "library",
		Short: "Scan and search local music",
		Args:  cobra.NoArgs,
	}

	cmd.AddCommand(scanCommand(rootFlags), searchCommand(rootFlags))

	return cmd
}

// scanCommand returns library scan, which scans through the running gofi while one runs.
//
// Parameters:
//   - rootFlags: the root flags.
//
// Returns:
//   - *cobra.Command: the command.
func scanCommand(rootFlags *root.Flags) *cobra.Command {
	return &cobra.Command{
		Use:   "scan",
		Short: "Index the folders in library.paths, or the OS music folder",
		Args:  cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			return scanLibrary(cmd.Context(), cmd.OutOrStdout(), cmd.ErrOrStderr(), rootFlags.DataDir)
		},
	}
}

// searchCommand returns library search, which reads the database alongside a running gofi.
//
// Parameters:
//   - rootFlags: the root flags.
//
// Returns:
//   - *cobra.Command: the command.
func searchCommand(rootFlags *root.Flags) *cobra.Command {
	return &cobra.Command{
		Use:   "search QUERY...",
		Short: "Search the library by title, artist, album and genre",
		Args:  cobra.MinimumNArgs(1),
		RunE: owner.Reading(rootFlags, func(cmd *cobra.Command, args []string, sess *session.Session) error {
			return searchLibrary(cmd.Context(), cmd.OutOrStdout(), sess, strings.Join(args, " "))
		}),
	}
}
