// Copyright (c) 2026 - Nicholas Fedor <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

// Package library provides the CLI commands that scan and search the local library.
package library

import (
	"context"
	"errors"
	"io"
	"strings"

	"github.com/spf13/cobra"

	"github.com/nicholas-fedor/gofi/internal/session"
	rootFlags "github.com/nicholas-fedor/gofi/internal/ui/cli/flags/root"
	"github.com/nicholas-fedor/gofi/internal/ui/cli/librarycli"
)

// NewCommand creates the library command and its subcommands.
func NewCommand(root *rootFlags.RootFlags) *cobra.Command {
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
			RunE: withSession(root, func(ctx context.Context, w io.Writer,
				sess *session.Session, _ []string,
			) error {
				return librarycli.Scan(ctx, w, sess)
			}),
		},
		&cobra.Command{
			Use:   "search QUERY...",
			Short: "Search the library by title, artist, album and genre",
			Args:  cobra.MinimumNArgs(1),
			RunE: withSession(root, func(ctx context.Context, w io.Writer,
				sess *session.Session, args []string,
			) error {
				return librarycli.Search(ctx, w, sess, strings.Join(args, " "))
			}),
		},
	)

	return cmd
}

// withSession opens a session around run.
func withSession(
	root *rootFlags.RootFlags,
	run func(ctx context.Context, w io.Writer, sess *session.Session, args []string) error,
) func(*cobra.Command, []string) error {
	return func(cmd *cobra.Command, args []string) error {
		sess, err := session.Open(cmd.Context(), root.DataDir)
		if err != nil {
			return err
		}

		return errors.Join(run(cmd.Context(), cmd.OutOrStdout(), sess, args), sess.Close())
	}
}
