// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package library

import (
	"context"
	"errors"
	"fmt"
	"io"
	"strings"

	"github.com/spf13/cobra"

	"github.com/nicholas-fedor/gofi/internal/session"
	"github.com/nicholas-fedor/gofi/internal/ui/cli/flags/root"
	"github.com/nicholas-fedor/gofi/internal/ui/cli/librarycli"
)

// NewCommand creates the library command and its subcommands.
func NewCommand(rootFlags *root.Flags) *cobra.Command {
	cmd := &cobra.Command{
		Use:   "library",
		Short: "Scan and search local music",
		Args:  cobra.NoArgs,
	}

	cmd.AddCommand(
		&cobra.Command{
			Use:   "scan",
			Short: "Index the folders in library.paths, or the OS music folder",
			Args:  cobra.NoArgs,
			RunE: func(cmd *cobra.Command, _ []string) error {
				return scanAction(cmd.Context(), cmd.OutOrStdout(), cmd.ErrOrStderr(), rootFlags.DataDir)
			},
		},
		&cobra.Command{
			Use:   "search QUERY...",
			Short: "Search the library by title, artist, album and genre",
			Args:  cobra.MinimumNArgs(1),
			RunE:  reading(rootFlags, searchAction),
		},
	)

	return cmd
}

// scanAction indexes the library folders, through the running gofi while one runs.
func scanAction(ctx context.Context, out, errOut io.Writer, dataDir string) error {
	err := librarycli.Scan(ctx, out, errOut, dataDir)
	if err != nil {
		return fmt.Errorf("library scan: %w", err)
	}

	return nil
}

// searchAction searches the library for the arguments joined as one query.
func searchAction(ctx context.Context, out io.Writer, sess *session.Session, args []string) error {
	err := librarycli.Search(ctx, out, sess, strings.Join(args, " "))
	if err != nil {
		return fmt.Errorf("library search: %w", err)
	}

	return nil
}

// reading opens a read-only session around run, which takes no instance lock, so the command
// works the same alongside a running gofi. The session closes after run, whatever run returns.
//
// Parameters:
//   - rootFlags: the root flags.
//   - run: the command body.
//
// Returns:
//   - func(*cobra.Command, []string) error: the RunE function.
func reading(
	rootFlags *root.Flags,
	run func(ctx context.Context, out io.Writer, sess *session.Session, args []string) error,
) func(*cobra.Command, []string) error {
	return func(cmd *cobra.Command, args []string) error {
		sess, err := session.OpenReadOnly(cmd.Context(), rootFlags.DataDir)
		if err != nil {
			return fmt.Errorf("library: %w", err)
		}

		return errors.Join(run(cmd.Context(), cmd.OutOrStdout(), sess, args), sess.Close())
	}
}
