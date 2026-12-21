// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package favorite

import (
	"context"
	"fmt"
	"io"

	"github.com/spf13/cobra"

	"github.com/nicholas-fedor/gofi/internal/cli/flags/favorite"
	"github.com/nicholas-fedor/gofi/internal/cli/flags/root"
	"github.com/nicholas-fedor/gofi/internal/cli/owner"
	"github.com/nicholas-fedor/gofi/internal/library/favorites"
	"github.com/nicholas-fedor/gofi/internal/session"
)

// NewCommand returns the favorite command. While gofi runs, add and remove go through it over its
// socket, and list reads the database alongside it.
//
// Parameters:
//   - rootFlags: the root flags, whose data directory selects the session.
//
// Returns:
//   - *cobra.Command: the command.
func NewCommand(rootFlags *root.Flags) *cobra.Command {
	cmd := &cobra.Command{
		Use:   "favorite",
		Short: "Mark tracks, albums, artists, and stations as favorites",
		Long:  "Manage your favorite tracks, albums, artists, and radio stations.",
		Args:  cobra.NoArgs,
	}

	cmd.AddCommand(
		changeCommand(rootFlags, "add",
			"Add a favorite", addFavorite),
		changeCommand(rootFlags, "remove", "Remove a favorite",
			removeFavorite),
		listCommand(rootFlags),
	)

	return cmd
}

// changeCommand returns favorite add or favorite remove, which take the same flags.
//
// Parameters:
//   - rootFlags: the root flags.
//   - name: add or remove.
//   - short: the command's summary.
//   - change: marks or unmarks the target.
//
// Returns:
//   - *cobra.Command: the command.
func changeCommand(
	rootFlags *root.Flags, name, short string, change func(ctx context.Context, out io.Writer, dataDir string,
		target favorites.Target) error,
) *cobra.Command {
	var flags favorite.TargetFlags

	cmd := &cobra.Command{
		Use:   name + " --current [--album | --artist] | --station NAME",
		Short: short,
		Long: short + ". --current takes the current track or station. --album and --artist take its album or " +
			"artist instead. --station takes one of your radio stations.",
		Example: "  gofi favorite " + name + " --current\n  gofi favorite " + name + " --current --album\n" +
			"  gofi favorite " + name + " --station \"Groove Salad\"",
		Args: cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			if cmd.Flags().Changed(favorite.StationFlag) && flags.Station == "" {
				return fmt.Errorf("favorite %s: %w", name, errBadTarget)
			}

			target, err := targetOf(&flags)
			if err != nil {
				return fmt.Errorf("favorite %s: %w", name, err)
			}

			return change(cmd.Context(), cmd.OutOrStdout(), rootFlags.DataDir, target)
		},
	}

	flags.Bind(cmd.Flags())
	cmd.MarkFlagsOneRequired(favorite.CurrentFlag, favorite.StationFlag)
	cmd.MarkFlagsMutuallyExclusive(favorite.CurrentFlag, favorite.StationFlag)
	cmd.MarkFlagsMutuallyExclusive(favorite.AlbumFlag, favorite.ArtistFlag)

	return cmd
}

// listCommand returns favorite list, which reads the database alongside a running gofi.
//
// Parameters:
//   - rootFlags: the root flags.
//
// Returns:
//   - *cobra.Command: the command.
func listCommand(rootFlags *root.Flags) *cobra.Command {
	var flags favorite.ListFlags

	cmd := &cobra.Command{
		Use:     "list",
		Short:   "List your favorites",
		Long:    "List your favorites. The newest comes first. --kind lists one kind only.",
		Example: "  gofi favorite list\n  gofi favorite list --kind album",
		Args:    cobra.NoArgs,
		RunE: func(cmd *cobra.Command, args []string) error {
			kind := favorites.AnyKind

			if flags.Kind != "" {
				parsed, err := favorites.ParseKind(flags.Kind)
				if err != nil {
					return fmt.Errorf("favorite list: %w", err)
				}

				kind = parsed
			}

			return owner.Reading(rootFlags, func(cmd *cobra.Command, _ []string, sess *session.Session) error {
				return listFavorites(cmd.Context(), cmd.OutOrStdout(), sess, kind)
			})(cmd, args)
		},
	}

	flags.Bind(cmd.Flags())

	return cmd
}
