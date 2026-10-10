// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package podcast

import (
	"errors"
	"fmt"
	"strings"

	"github.com/spf13/cobra"

	"github.com/nicholas-fedor/gofi/internal/session"
	"github.com/nicholas-fedor/gofi/internal/ui/cli/flags/podcast"
	"github.com/nicholas-fedor/gofi/internal/ui/cli/flags/root"
	"github.com/nicholas-fedor/gofi/internal/ui/cli/podcastcli"
)

// playArgs is the most arguments podcast play takes: the podcast and the episode.
const playArgs = 2

// NewCommand returns the podcast command. While gofi runs, podcast add, import, refresh and
// remove go through it over its socket, so the running gofi fetches the feeds and keeps the
// change, and podcast play plays in it.
//
// Parameters:
//   - rootFlags: the root flags, whose data directory names the session.
//
// Returns:
//   - *cobra.Command: the command.
func NewCommand(rootFlags *root.Flags) *cobra.Command {
	cmd := &cobra.Command{
		Use:   "podcast",
		Short: "Add, list, refresh, play and remove podcasts",
		Long: "Subscribe to podcasts by their RSS or Atom feed and play their episodes, each from where it " +
			"stopped. While gofi runs, it refreshes the feeds every podcasts.refresh_hours hours.",
		Args: cobra.NoArgs,
	}

	cmd.AddCommand(
		&cobra.Command{
			Use:     "add URL",
			Short:   "Subscribe to a podcast by its feed URL",
			Example: `  gofi podcast add https://feeds.example.com/song-exploder.xml`,
			Args:    cobra.ExactArgs(1),
			RunE: func(cmd *cobra.Command, args []string) error {
				return podcastcli.Add(cmd.Context(), cmd.OutOrStdout(), rootFlags.DataDir, args[0])
			},
		},
		&cobra.Command{
			Use:   "list",
			Short: "List the podcasts",
			Args:  cobra.NoArgs,
			RunE: reading(rootFlags, func(cmd *cobra.Command, _ []string, sess *session.Session) error {
				return podcastcli.List(cmd.Context(), cmd.OutOrStdout(), sess)
			}),
		},
		episodesCommand(rootFlags),
		&cobra.Command{
			Use:   "refresh [NAME...]",
			Short: "Fetch the feed of a podcast, or of every podcast",
			Args:  cobra.ArbitraryArgs,
			RunE: func(cmd *cobra.Command, args []string) error {
				return podcastcli.Refresh(cmd.Context(), cmd.OutOrStdout(), rootFlags.DataDir, strings.Join(args, " "))
			},
		},
		&cobra.Command{
			Use:   "remove NAME...",
			Short: "Unsubscribe from a podcast",
			Args:  cobra.MinimumNArgs(1),
			RunE: func(cmd *cobra.Command, args []string) error {
				return podcastcli.Remove(cmd.Context(), cmd.OutOrStdout(), rootFlags.DataDir, strings.Join(args, " "))
			},
		},
		playCommand(rootFlags),
	)

	cmd.AddCommand(opmlCommands(rootFlags)...)

	return cmd
}

// episodesCommand returns podcast episodes.
//
// Parameters:
//   - rootFlags: the root flags.
//
// Returns:
//   - *cobra.Command: the command.
func episodesCommand(rootFlags *root.Flags) *cobra.Command {
	var episodesFlags podcast.EpisodesFlags

	cmd := &cobra.Command{
		Use:     "episodes NAME...",
		Short:   "List a podcast's episodes, newest first",
		Long:    "List a podcast's episodes, newest first, with their numbers, which podcast play takes.",
		Example: `  gofi podcast episodes "Song Exploder" --limit 5`,
		Args:    cobra.MinimumNArgs(1),
		RunE: reading(rootFlags, func(cmd *cobra.Command, args []string, sess *session.Session) error {
			name := strings.Join(args, " ")

			return podcastcli.Episodes(cmd.Context(), cmd.OutOrStdout(), sess, name, episodesFlags.Limit)
		}),
	}

	episodesFlags.Bind(cmd.Flags())

	return cmd
}

// playCommand returns podcast play.
//
// Parameters:
//   - rootFlags: the root flags.
//
// Returns:
//   - *cobra.Command: the command.
func playCommand(rootFlags *root.Flags) *cobra.Command {
	return &cobra.Command{
		Use:   "play NAME [EPISODE]",
		Short: "Play an episode in the running gofi, where it stopped",
		Long: "Play an episode in the running gofi, from where it stopped. EPISODE is its number in podcast " +
			"episodes, 1 for the newest, or its title. Without it, the newest episode stopped partway plays, " +
			"else the newest one not finished.",
		Example: `  gofi podcast play "Song Exploder"
  gofi podcast play "Song Exploder" 3`,
		Args: cobra.RangeArgs(1, playArgs),
		RunE: func(cmd *cobra.Command, args []string) error {
			episode := ""
			if len(args) == playArgs {
				episode = args[1]
			}

			return podcastcli.Play(cmd.Context(), cmd.OutOrStdout(), rootFlags.DataDir, args[0], episode)
		},
	}
}

// opmlCommands returns podcast import and podcast export.
//
// Parameters:
//   - rootFlags: the root flags.
//
// Returns:
//   - []*cobra.Command: import, then export.
func opmlCommands(rootFlags *root.Flags) []*cobra.Command {
	return []*cobra.Command{
		{
			Use:   "import OPML",
			Short: "Subscribe to every podcast of an OPML subscription list",
			Args:  cobra.ExactArgs(1),
			RunE: func(cmd *cobra.Command, args []string) error {
				return podcastcli.Import(cmd.Context(), cmd.OutOrStdout(), rootFlags.DataDir, args[0])
			},
		},
		{
			Use:   "export OPML",
			Short: "Write the podcasts as an OPML subscription list, or to standard output for -",
			Args:  cobra.ExactArgs(1),
			RunE: reading(rootFlags, func(cmd *cobra.Command, args []string, sess *session.Session) error {
				return podcastcli.Export(cmd.Context(), cmd.OutOrStdout(), sess, args[0])
			}),
		},
	}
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
			return fmt.Errorf("podcast: %w", err)
		}

		return errors.Join(run(cmd, args, sess), sess.Close())
	}
}
