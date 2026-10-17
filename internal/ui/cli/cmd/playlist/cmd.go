// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package playlist

import (
	"errors"
	"fmt"
	"os"
	"strings"

	"github.com/spf13/cobra"

	"github.com/nicholas-fedor/gofi/internal/library/playlists"
	"github.com/nicholas-fedor/gofi/internal/session"
	"github.com/nicholas-fedor/gofi/internal/ui/cli/flags/playlist"
	"github.com/nicholas-fedor/gofi/internal/ui/cli/flags/root"
	"github.com/nicholas-fedor/gofi/internal/ui/cli/playlistcli"
)

// NewCommand returns the playlist command. While gofi runs, the changes and playlist play go
// through it over its socket, and playlist list and show read the database alongside it.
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

	cmd.AddCommand(readCommands(rootFlags)...)
	cmd.AddCommand(nameCommands(rootFlags)...)
	cmd.AddCommand(deleteCommand(rootFlags), addCommand(rootFlags))
	cmd.AddCommand(positionCommands(rootFlags)...)
	cmd.AddCommand(playCommand(rootFlags))

	return cmd
}

// readCommands returns playlist list and show, which read the database.
//
// Parameters:
//   - rootFlags: the root flags.
//
// Returns:
//   - []*cobra.Command: list, then show.
func readCommands(rootFlags *root.Flags) []*cobra.Command {
	return []*cobra.Command{
		{
			Use:   "list",
			Short: "List the playlists",
			Args:  cobra.NoArgs,
			RunE: reading(rootFlags, func(cmd *cobra.Command, _ []string, sess *session.Session) error {
				return playlistcli.List(cmd.Context(), cmd.OutOrStdout(), sess)
			}),
		},
		{
			Use:   "show NAME...",
			Short: "List a playlist's entries, with their positions",
			Long: "List a playlist's entries, with the positions playlist remove and move take, and why an " +
				"entry cannot play when it cannot: source removed, or missing.",
			Args: cobra.MinimumNArgs(1),
			RunE: reading(rootFlags, func(cmd *cobra.Command, args []string, sess *session.Session) error {
				return playlistcli.Show(cmd.Context(), cmd.OutOrStdout(), sess, strings.Join(args, " "))
			}),
		},
	}
}

// nameCommands returns playlist create and rename.
//
// Parameters:
//   - rootFlags: the root flags.
//
// Returns:
//   - []*cobra.Command: create, then rename.
func nameCommands(rootFlags *root.Flags) []*cobra.Command {
	return []*cobra.Command{
		{
			Use:     "create NAME...",
			Short:   "Create an empty playlist",
			Example: `  gofi playlist create Road Trip`,
			Args:    cobra.MinimumNArgs(1),
			RunE: func(cmd *cobra.Command, args []string) error {
				return playlistcli.Create(cmd.Context(), cmd.OutOrStdout(), rootFlags.DataDir, strings.Join(args, " "))
			},
		},
		{
			Use:     "rename NAME NEW",
			Short:   "Rename a playlist",
			Long:    "Rename a playlist. Quote a name of several words.",
			Example: `  gofi playlist rename "Road Trip" "Road Trip 2026"`,
			Args:    cobra.ExactArgs(2), //nolint:mnd // The old name and the new one.
			RunE: func(cmd *cobra.Command, args []string) error {
				return playlistcli.Rename(cmd.Context(), cmd.OutOrStdout(), rootFlags.DataDir, args[0], args[1])
			},
		},
	}
}

// positionCommands returns playlist remove and move, which take entries by their positions.
//
// Parameters:
//   - rootFlags: the root flags.
//
// Returns:
//   - []*cobra.Command: remove, then move.
func positionCommands(rootFlags *root.Flags) []*cobra.Command {
	return []*cobra.Command{
		{
			Use:   "remove NAME... POSITION...",
			Short: "Remove entries from a playlist by their positions",
			Long: "Remove entries from a playlist by the positions playlist show lists. The positions are the " +
				"numbers at the end, so quote a name that ends in a number.",
			Example: `  gofi playlist remove Road Trip 3 5
  gofi playlist remove "Top 40" 1`,
			Args: cobra.MinimumNArgs(2), //nolint:mnd // A name and a position.
			RunE: func(cmd *cobra.Command, args []string) error {
				name, positions, err := playlistcli.RemoveArgs(args)
				if err != nil {
					return fmt.Errorf("playlist remove: %w", err)
				}

				return playlistcli.Remove(cmd.Context(), cmd.OutOrStdout(), rootFlags.DataDir, name, positions)
			},
		},
		{
			Use:     "move NAME... FROM TO",
			Short:   "Move an entry of a playlist to another position",
			Long:    "Move the entry at position FROM, as playlist show lists it, to position TO.",
			Example: `  gofi playlist move Road Trip 7 1`,
			Args:    cobra.MinimumNArgs(3), //nolint:mnd // A name and two positions.
			RunE: func(cmd *cobra.Command, args []string) error {
				name, from, to, err := playlistcli.MoveArgs(args)
				if err != nil {
					return fmt.Errorf("playlist move: %w", err)
				}

				return playlistcli.Move(cmd.Context(), cmd.OutOrStdout(), rootFlags.DataDir, name, from, to)
			},
		},
	}
}

// addCommand returns playlist add.
//
// Parameters:
//   - rootFlags: the root flags.
//
// Returns:
//   - *cobra.Command: the command.
func addCommand(rootFlags *root.Flags) *cobra.Command {
	var addFlags playlist.AddFlags

	cmd := &cobra.Command{
		Use:   "add NAME... --current | --queue",
		Short: "Add the playing track, or the whole queue, to a playlist",
		Long: "Add the playing track, or every track in the queue in play order, to the end of a playlist. " +
			"While gofi is closed, they come from the queue it resumes. Radio stations are left out.",
		Example: `  gofi playlist add Road Trip --current
  gofi playlist add Road Trip --queue`,
		Args: cobra.MinimumNArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			pick := playlists.PickCurrent
			if addFlags.Queue {
				pick = playlists.PickQueue
			}

			return playlistcli.Add(cmd.Context(), cmd.OutOrStdout(), rootFlags.DataDir, strings.Join(args, " "), pick)
		},
	}

	addFlags.Bind(cmd.Flags())
	cmd.MarkFlagsOneRequired(playlist.CurrentFlag, playlist.QueueFlag)
	cmd.MarkFlagsMutuallyExclusive(playlist.CurrentFlag, playlist.QueueFlag)

	return cmd
}

// deleteCommand returns playlist delete.
//
// Parameters:
//   - rootFlags: the root flags.
//
// Returns:
//   - *cobra.Command: the command.
func deleteCommand(rootFlags *root.Flags) *cobra.Command {
	var deleteFlags playlist.DeleteFlags

	cmd := &cobra.Command{
		Use:   "delete NAME...",
		Short: "Delete a playlist",
		Long: "Delete a playlist with its entries, after asking on the terminal. --yes deletes without asking, " +
			"and without a terminal to ask on, delete needs it.",
		Example: `  gofi playlist delete Road Trip
  gofi playlist delete Road Trip --yes`,
		Args: cobra.MinimumNArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			confirm := playlistcli.TerminalConfirm(os.Stdin, cmd.ErrOrStderr())
			if deleteFlags.Yes {
				confirm = playlistcli.Yes
			}

			return playlistcli.Delete(cmd.Context(), cmd.OutOrStdout(), rootFlags.DataDir, strings.Join(args, " "),
				confirm)
		},
	}

	deleteFlags.Bind(cmd.Flags())

	return cmd
}

// playCommand returns playlist play.
//
// Parameters:
//   - rootFlags: the root flags.
//
// Returns:
//   - *cobra.Command: the command.
func playCommand(rootFlags *root.Flags) *cobra.Command {
	var playFlags playlist.PlayFlags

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
				return playlistcli.Shuffle(cmd.Context(), cmd.OutOrStdout(), rootFlags.DataDir, name)
			}

			return playlistcli.Play(cmd.Context(), cmd.OutOrStdout(), rootFlags.DataDir, name)
		},
	}

	playFlags.Bind(cmd.Flags())

	return cmd
}

// reading opens a read-only session for the length of one command that only reads, which takes
// no instance lock, so the command works the same alongside a running gofi.
//
// Parameters:
//   - rootFlags: the root flags.
//   - run: the command body.
//
// Returns:
//   - func(*cobra.Command, []string) error: the RunE function.
func reading(
	rootFlags *root.Flags, run func(cmd *cobra.Command, args []string, sess *session.Session) error,
) func(*cobra.Command, []string) error {
	return func(cmd *cobra.Command, args []string) error {
		sess, err := session.OpenReadOnly(cmd.Context(), rootFlags.DataDir)
		if err != nil {
			return fmt.Errorf("playlist: %w", err)
		}

		return errors.Join(run(cmd, args, sess), sess.Close())
	}
}
