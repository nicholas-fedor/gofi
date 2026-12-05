// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package podcast

import (
	"strings"

	"github.com/spf13/cobra"

	podcastflags "github.com/nicholas-fedor/gofi/internal/cli/flags/podcast"
	"github.com/nicholas-fedor/gofi/internal/cli/flags/root"
	"github.com/nicholas-fedor/gofi/internal/cli/owner"
	"github.com/nicholas-fedor/gofi/internal/session"
)

// NewCommand returns the podcast command. While gofi runs, podcast add, import, refresh and
// remove go through it over its socket. The running gofi then fetches the feeds and keeps the
// change. Podcast play plays in it too. A private feed's URL never crosses the socket, so a
// private feed is added while gofi is closed.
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
		addCommand(rootFlags), listCommand(rootFlags), episodesCommand(rootFlags), refreshCommand(rootFlags),
		removeCommand(rootFlags), playCommand(rootFlags), importCommand(rootFlags), exportCommand(rootFlags),
	)

	return cmd
}

// addCommand returns podcast add.
//
// Parameters:
//   - rootFlags: the root flags.
//
// Returns:
//   - *cobra.Command: the command.
func addCommand(rootFlags *root.Flags) *cobra.Command {
	var addFlags podcastflags.AddFlags

	cmd := &cobra.Command{
		Use:   "add URL | -",
		Short: "Subscribe to a podcast by its feed URL",
		Long: "Subscribe to a podcast by its feed URL. A private feed's URL carries a token or a password, " +
			"so it stays off the command line. With - in place of the URL, gofi asks for it without showing " +
			"it. It keeps a private feed's URL in the secrets store. A URL with a user name or a query " +
			"string is private, and " +
			"so is one added with --private, for a feed whose token is in its path. gofi asks for the secrets " +
			"file's passphrase when your credentials live there. A private feed is added while gofi is closed.",
		Example: `  gofi podcast add https://feeds.example.com/song-exploder.xml
  gofi podcast add -
  gofi podcast add - --private`,
		Args: cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			feed := feedArg{url: args[0], private: addFlags.Private}

			return addPodcast(cmd.Context(), cmd.OutOrStdout(), rootFlags.DataDir, feed, commandOptions(cmd))
		},
	}

	addFlags.Bind(cmd.Flags())

	return cmd
}

// listCommand returns podcast list.
//
// Parameters:
//   - rootFlags: the root flags.
//
// Returns:
//   - *cobra.Command: the command.
func listCommand(rootFlags *root.Flags) *cobra.Command {
	return &cobra.Command{
		Use:   "list",
		Short: "List the podcasts",
		Args:  cobra.NoArgs,
		RunE: owner.Reading(rootFlags, func(cmd *cobra.Command, _ []string, sess *session.Session) error {
			return listPodcasts(cmd.Context(), cmd.OutOrStdout(), sess)
		}),
	}
}

// episodesCommand returns podcast episodes.
//
// Parameters:
//   - rootFlags: the root flags.
//
// Returns:
//   - *cobra.Command: the command.
func episodesCommand(rootFlags *root.Flags) *cobra.Command {
	var episodesFlags podcastflags.EpisodesFlags

	cmd := &cobra.Command{
		Use:     "episodes NAME...",
		Short:   "List a podcast's episodes, newest first",
		Long:    "List a podcast's episodes, newest first. Each has the number podcast play takes.",
		Example: `  gofi podcast episodes "Song Exploder" --limit 5`,
		Args:    cobra.MinimumNArgs(1),
		RunE: owner.Reading(rootFlags, func(cmd *cobra.Command, args []string, sess *session.Session) error {
			name := strings.Join(args, " ")

			return listEpisodes(cmd.Context(), cmd.OutOrStdout(), sess, name, episodesFlags.Limit)
		}),
	}

	episodesFlags.Bind(cmd.Flags())

	return cmd
}

// refreshCommand returns podcast refresh.
//
// Parameters:
//   - rootFlags: the root flags.
//
// Returns:
//   - *cobra.Command: the command.
func refreshCommand(rootFlags *root.Flags) *cobra.Command {
	return &cobra.Command{
		Use:   "refresh [NAME...]",
		Short: "Fetch the feed of a podcast, or of every podcast",
		Args:  cobra.ArbitraryArgs,
		RunE: func(cmd *cobra.Command, args []string) error {
			return refreshPodcasts(cmd.Context(), cmd.OutOrStdout(), rootFlags.DataDir, strings.Join(args, " "),
				commandOptions(cmd))
		},
	}
}

// removeCommand returns podcast remove.
//
// Parameters:
//   - rootFlags: the root flags.
//
// Returns:
//   - *cobra.Command: the command.
func removeCommand(rootFlags *root.Flags) *cobra.Command {
	return &cobra.Command{
		Use:   "remove NAME...",
		Short: "Unsubscribe from a podcast",
		Args:  cobra.MinimumNArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			return removePodcast(cmd.Context(), cmd.OutOrStdout(), rootFlags.DataDir, strings.Join(args, " "),
				commandOptions(cmd))
		},
	}
}

// playCommand returns podcast play.
//
// Parameters:
//   - rootFlags: the root flags.
//
// Returns:
//   - *cobra.Command: the command.
func playCommand(rootFlags *root.Flags) *cobra.Command {
	var playFlags podcastflags.PlayFlags

	cmd := &cobra.Command{
		Use:   "play NAME...",
		Short: "Play an episode in the running gofi, where it stopped",
		Long: "Play an episode of a podcast in the running gofi, from where it stopped. --episode names it by " +
			"its title or its number in podcast episodes, where 1 is the newest. Without it, the newest episode " +
			"stopped partway plays, else the newest one not finished.",
		Example: `  gofi podcast play Song Exploder
  gofi podcast play Song Exploder --episode 3`,
		Args: cobra.MinimumNArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			return playEpisode(cmd.Context(), cmd.OutOrStdout(), rootFlags.DataDir, strings.Join(args, " "),
				playFlags.Episode)
		},
	}

	playFlags.Bind(cmd.Flags())

	return cmd
}

// importCommand returns podcast import.
//
// Parameters:
//   - rootFlags: the root flags.
//
// Returns:
//   - *cobra.Command: the command.
func importCommand(rootFlags *root.Flags) *cobra.Command {
	return &cobra.Command{
		Use:   "import OPML",
		Short: "Subscribe to every podcast of an OPML subscription list",
		Long: "Subscribe to every podcast of an OPML subscription list, such as another podcast app exports. " +
			"A feed whose URL has a user name or a query string is private. Its URL goes into the secrets " +
			"store, and it is added while gofi is closed.",
		Args: cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			return importPodcasts(cmd.Context(), cmd.OutOrStdout(), rootFlags.DataDir, args[0], commandOptions(cmd))
		},
	}
}

// exportCommand returns podcast export.
//
// Parameters:
//   - rootFlags: the root flags.
//
// Returns:
//   - *cobra.Command: the command.
func exportCommand(rootFlags *root.Flags) *cobra.Command {
	var exportFlags podcastflags.ExportFlags

	cmd := &cobra.Command{
		Use:   "export OPML",
		Short: "Write the podcasts to an OPML subscription list, or to standard output for -",
		Long: "Write the podcasts to an OPML subscription list, which other podcast apps import. Only you can " +
			"read the file. With - in place of the file, the list goes to standard output. The private feeds " +
			"are left out and counted. With " +
			"--with-credentials they are written too, with their full URLs from the secrets store. The " +
			"file then holds their credentials, so keep it safe.",
		Example: `  gofi podcast export podcasts.opml
  gofi podcast export podcasts.opml --with-credentials`,
		Args: cobra.ExactArgs(1),
		RunE: owner.Reading(rootFlags, func(cmd *cobra.Command, args []string, sess *session.Session) error {
			if exportFlags.WithCredentials {
				return exportWithCredentials(cmd.Context(), cmd.OutOrStdout(), sess, args[0], commandOptions(cmd))
			}

			return exportPodcasts(cmd.Context(), cmd.OutOrStdout(), cmd.ErrOrStderr(), sess, args[0])
		}),
	}

	exportFlags.Bind(cmd.Flags())

	return cmd
}
