// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package playlist

import (
	"fmt"
	"os"
	"strings"

	"github.com/spf13/cobra"

	playlistflags "github.com/nicholas-fedor/gofi/internal/cli/flags/playlist"
	"github.com/nicholas-fedor/gofi/internal/cli/flags/root"
	"github.com/nicholas-fedor/gofi/internal/cli/owner"
	"github.com/nicholas-fedor/gofi/internal/playback/queue"
	"github.com/nicholas-fedor/gofi/internal/session"
)

// Argument counts.
const (
	// renameArgs is how many arguments playlist rename takes: the old name and the new one.
	renameArgs = 2
	// removeArgsMin is the fewest arguments playlist remove takes: a name and a position.
	removeArgsMin = 2
	// moveArgsMin is the fewest arguments playlist move takes: a name and two positions.
	moveArgsMin = 3
)

// NewCommand returns the playlist command. While gofi runs, the changes and playlist play go
// through it over its socket. Playlist list and show read the database alongside it.
//
// Parameters:
//   - rootFlags: the root flags, whose data directory names the session.
//
// Returns:
//   - *cobra.Command: the command.
func NewCommand(rootFlags *root.Flags) *cobra.Command {
	cmd := &cobra.Command{
		Use:   "playlist",
		Short: "Create, edit and play your own playlists",
		Long: "Keep playlists of your own in gofi, mixing tracks and podcast episodes from any source. A " +
			"playlist's name joins the words you give it. Entries whose source is gone, such as a removed " +
			"server or a moved file, stay in the playlist, are shown as unavailable, and are skipped when it plays.",
		Args: cobra.NoArgs,
	}

	cmd.AddCommand(
		listCommand(rootFlags), showCommand(rootFlags),
		createCommand(rootFlags), renameCommand(rootFlags),
		deleteCommand(rootFlags), addCommand(rootFlags),
		removeCommand(rootFlags), moveCommand(rootFlags),
		playCommand(rootFlags),
	)

	return cmd
}

// listCommand returns playlist list.
//
// Parameters:
//   - rootFlags: the root flags.
//
// Returns:
//   - *cobra.Command: the command.
func listCommand(rootFlags *root.Flags) *cobra.Command {
	var listFlags playlistflags.ListFlags

	cmd := &cobra.Command{
		Use:   "list",
		Short: "List the playlists",
		Long: "List the playlists, the newest first. Pass --sort to list them in another order the Playlists " +
			"view offers, as its help names them.",
		Example: `  gofi playlist list
  gofi playlist list --sort name`,
		Args: cobra.NoArgs,
		RunE: owner.Reading(rootFlags, func(cmd *cobra.Command, _ []string, sess *session.Session) error {
			return listPlaylists(cmd.Context(), cmd.OutOrStdout(), sess, listFlags.Sort)
		}),
	}

	listFlags.Bind(cmd.Flags())

	return cmd
}

// showCommand returns playlist show.
//
// Parameters:
//   - rootFlags: the root flags.
//
// Returns:
//   - *cobra.Command: the command.
func showCommand(rootFlags *root.Flags) *cobra.Command {
	return &cobra.Command{
		Use:   "show NAME...",
		Short: "List a playlist's entries, with their positions",
		Long: "List a playlist's entries, with the positions playlist remove and move take, and why an " +
			"entry cannot play when it cannot: source removed, or missing.",
		Args: cobra.MinimumNArgs(1),
		RunE: owner.Reading(rootFlags, func(cmd *cobra.Command, args []string, sess *session.Session) error {
			return showPlaylist(cmd.Context(), cmd.OutOrStdout(), sess, strings.Join(args, " "))
		}),
	}
}

// createCommand returns playlist create.
//
// Parameters:
//   - rootFlags: the root flags.
//
// Returns:
//   - *cobra.Command: the command.
func createCommand(rootFlags *root.Flags) *cobra.Command {
	return &cobra.Command{
		Use:     "create NAME...",
		Short:   "Create an empty playlist",
		Example: `  gofi playlist create Road Trip`,
		Args:    cobra.MinimumNArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			return createPlaylist(cmd.Context(), cmd.OutOrStdout(), rootFlags.DataDir, strings.Join(args, " "))
		},
	}
}

// renameCommand returns playlist rename.
//
// Parameters:
//   - rootFlags: the root flags.
//
// Returns:
//   - *cobra.Command: the command.
func renameCommand(rootFlags *root.Flags) *cobra.Command {
	return &cobra.Command{
		Use:     "rename NAME NEW",
		Short:   "Rename a playlist",
		Long:    "Rename a playlist. Quote a name of several words.",
		Example: `  gofi playlist rename "Road Trip" "Road Trip 2026"`,
		Args:    cobra.ExactArgs(renameArgs),
		RunE: func(cmd *cobra.Command, args []string) error {
			return renamePlaylist(cmd.Context(), cmd.OutOrStdout(), rootFlags.DataDir, args[0], args[1])
		},
	}
}

// deleteCommand returns playlist delete.
//
// Parameters:
//   - rootFlags: the root flags.
//
// Returns:
//   - *cobra.Command: the command.
func deleteCommand(rootFlags *root.Flags) *cobra.Command {
	var deleteFlags playlistflags.DeleteFlags

	cmd := &cobra.Command{
		Use:   "delete NAME...",
		Short: "Delete a playlist",
		Long: "Delete a playlist with its entries, after asking on the terminal. --yes deletes without asking, " +
			"and without a terminal to ask on, delete needs it. A playlist whose entries change while delete " +
			"asks is kept.",
		Example: `  gofi playlist delete Road Trip
  gofi playlist delete Road Trip --yes`,
		Args: cobra.MinimumNArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			ask := deleteFlags.Func(os.Stdin, cmd.ErrOrStderr(), ErrNeedsYes)

			return deletePlaylist(cmd.Context(), cmd.OutOrStdout(), rootFlags.DataDir, strings.Join(args, " "), ask)
		},
	}

	deleteFlags.Bind(cmd.Flags())

	return cmd
}

// addCommand returns playlist add.
//
// Parameters:
//   - rootFlags: the root flags.
//
// Returns:
//   - *cobra.Command: the command.
func addCommand(rootFlags *root.Flags) *cobra.Command {
	var addFlags playlistflags.AddFlags

	cmd := &cobra.Command{
		Use:   "add NAME... --current | --queue",
		Short: "Add the playing track, or the whole queue, to a playlist",
		Long: "Add the playing track, or every track in the queue in play order, to the end of a playlist. " +
			"While gofi is closed, they come from the queue it resumes. Radio stations are left out.",
		Example: `  gofi playlist add Road Trip --current
  gofi playlist add Road Trip --queue`,
		Args: cobra.MinimumNArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			pick := queue.PickCurrent
			if addFlags.Queue {
				pick = queue.PickQueue
			}

			return addToPlaylist(cmd.Context(), cmd.OutOrStdout(), rootFlags.DataDir, strings.Join(args, " "), pick)
		},
	}

	addFlags.Bind(cmd.Flags())
	cmd.MarkFlagsOneRequired(playlistflags.CurrentFlag, playlistflags.QueueFlag)
	cmd.MarkFlagsMutuallyExclusive(playlistflags.CurrentFlag, playlistflags.QueueFlag)

	return cmd
}

// removeCommand returns playlist remove.
//
// Parameters:
//   - rootFlags: the root flags.
//
// Returns:
//   - *cobra.Command: the command.
func removeCommand(rootFlags *root.Flags) *cobra.Command {
	return &cobra.Command{
		Use:   "remove NAME... POSITION...",
		Short: "Remove entries from a playlist by their positions",
		Long: "Remove entries from a playlist by the positions playlist show lists. The positions are the " +
			"numbers at the end, so quote a name that ends in a number.",
		Example: `  gofi playlist remove Road Trip 3 5
  gofi playlist remove "Top 40" 1`,
		Args: cobra.MinimumNArgs(removeArgsMin),
		RunE: func(cmd *cobra.Command, args []string) error {
			name, positions, err := removeArgs(args)
			if err != nil {
				return fmt.Errorf("playlist remove: %w", err)
			}

			return removeFromPlaylist(cmd.Context(), cmd.OutOrStdout(), rootFlags.DataDir, name, positions)
		},
	}
}

// moveCommand returns playlist move.
//
// Parameters:
//   - rootFlags: the root flags.
//
// Returns:
//   - *cobra.Command: the command.
func moveCommand(rootFlags *root.Flags) *cobra.Command {
	return &cobra.Command{
		Use:     "move NAME... FROM TO",
		Short:   "Move an entry of a playlist to another position",
		Long:    "Move the entry at position FROM, as playlist show lists it, to position TO.",
		Example: `  gofi playlist move Road Trip 7 1`,
		Args:    cobra.MinimumNArgs(moveArgsMin),
		RunE: func(cmd *cobra.Command, args []string) error {
			name, from, to, err := moveArgs(args)
			if err != nil {
				return fmt.Errorf("playlist move: %w", err)
			}

			return moveInPlaylist(cmd.Context(), cmd.OutOrStdout(), rootFlags.DataDir, name, from, to)
		},
	}
}

// playCommand returns playlist play.
//
// Parameters:
//   - rootFlags: the root flags.
//
// Returns:
//   - *cobra.Command: the command.
func playCommand(rootFlags *root.Flags) *cobra.Command {
	var playFlags playlistflags.PlayFlags

	cmd := &cobra.Command{
		Use:   "play NAME...",
		Short: "Play a playlist in the running gofi",
		Long: "Replace the running gofi's queue with a playlist and play it from its first track, in the " +
			"shuffle mode the player is in. --shuffle turns shuffle on and starts at a random track. Entries " +
			"that cannot play are left out.",
		Example: `  gofi playlist play Road Trip
  gofi playlist play Road Trip --shuffle`,
		Args: cobra.MinimumNArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			name := strings.Join(args, " ")
			if playFlags.Shuffle {
				return shufflePlaylist(cmd.Context(), cmd.OutOrStdout(), rootFlags.DataDir, name)
			}

			return playPlaylist(cmd.Context(), cmd.OutOrStdout(), rootFlags.DataDir, name)
		},
	}

	playFlags.Bind(cmd.Flags())

	return cmd
}
