// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package favorite

import (
	"context"
	"fmt"
	"io"

	"github.com/spf13/cobra"

	"github.com/nicholas-fedor/gofi/internal/library/favorites"
	"github.com/nicholas-fedor/gofi/internal/session"
	"github.com/nicholas-fedor/gofi/internal/ui/cli/flags/favorite"
	"github.com/nicholas-fedor/gofi/internal/ui/cli/flags/root"
	"github.com/nicholas-fedor/gofi/internal/ui/cli/owner"
)

// NewCommand returns the favorite command. While gofi runs, add and remove go through it over its
// socket, and list reads the database alongside it.
//
// Parameters:
//   - rootFlags: the root flags, whose data directory names the session.
//
// Returns:
//   - *cobra.Command: the command.
func NewCommand(rootFlags *root.Flags) *cobra.Command {
	cmd := &cobra.Command{
		Use:   "favorite",
		Short: "Mark tracks, albums, artists and stations as favorites",
		Long: "Keep favorites of your own in gofi: tracks and podcast episodes, albums and artists from any " +
			"source, and your radio stations. A favorite whose source is gone, such as a removed server, a " +
			"moved file or a removed station, stays and is shown as unavailable.",
		Args: cobra.NoArgs,
	}

	cmd.AddCommand(addCommand(rootFlags), removeCommand(rootFlags), listCommand(rootFlags))

	return cmd
}

// addCommand returns favorite add.
//
// Parameters:
//   - rootFlags: the root flags.
//
// Returns:
//   - *cobra.Command: the command.
func addCommand(rootFlags *root.Flags) *cobra.Command {
	return changeCommand(rootFlags, "add",
		"Mark the track playing, its album or artist, or a station as a favorite", addFavorite)
}

// removeCommand returns favorite remove.
//
// Parameters:
//   - rootFlags: the root flags.
//
// Returns:
//   - *cobra.Command: the command.
func removeCommand(rootFlags *root.Flags) *cobra.Command {
	return changeCommand(rootFlags, "remove",
		"Unmark the track playing, its album or artist, or a station", removeFavorite)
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
		Long: short + ". --current takes the track playing, or the one a stopped queue is on, and while a " +
			"radio station plays, the station. While gofi is closed, it is the one in the queue gofi resumes. " +
			"--album and --artist take that track's album or artist instead. --station takes one of your " +
			"radio stations by its name.",
		Example: "  gofi favorite " + name + " --current\n  gofi favorite " + name + " --current --album\n" +
			"  gofi favorite " + name + " --station \"Groove Salad\"",
		Args: cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			if cmd.Flags().Changed(favorite.StationFlag) && flags.Station == "" {
				return fmt.Errorf("favorite %s: %w", name, ErrBadTarget)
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
		Use:   "list",
		Short: "List the favorites, newest first",
		Long: "List the favorites, newest first, with their kind, or only those of one kind with --kind, and " +
			"why one cannot play when it cannot: source removed, or missing.",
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
