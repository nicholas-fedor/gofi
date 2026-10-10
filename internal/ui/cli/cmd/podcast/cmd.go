// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package podcast

import (
	"errors"
	"fmt"
	"os"
	"strings"

	"github.com/spf13/cobra"

	"github.com/nicholas-fedor/gofi/internal/secrets"
	"github.com/nicholas-fedor/gofi/internal/session"
	"github.com/nicholas-fedor/gofi/internal/ui/cli/flags/podcast"
	"github.com/nicholas-fedor/gofi/internal/ui/cli/flags/root"
	"github.com/nicholas-fedor/gofi/internal/ui/cli/podcastcli"
)

// NewCommand returns the podcast command. While gofi runs, podcast add, import, refresh and
// remove go through it over its socket, so the running gofi fetches the feeds and keeps the
// change, and podcast play plays in it. A private feed's URL never crosses the socket, so a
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
		addCommand(rootFlags),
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
				return podcastcli.Refresh(cmd.Context(), cmd.OutOrStdout(), rootFlags.DataDir, strings.Join(args, " "),
					options(cmd))
			},
		},
		&cobra.Command{
			Use:   "remove NAME...",
			Short: "Unsubscribe from a podcast",
			Args:  cobra.MinimumNArgs(1),
			RunE: func(cmd *cobra.Command, args []string) error {
				return podcastcli.Remove(cmd.Context(), cmd.OutOrStdout(), rootFlags.DataDir, strings.Join(args, " "),
					options(cmd))
			},
		},
		playCommand(rootFlags),
	)

	cmd.AddCommand(opmlCommands(rootFlags)...)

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
	var addFlags podcast.AddFlags

	cmd := &cobra.Command{
		Use:   "add URL | -",
		Short: "Subscribe to a podcast by its feed URL",
		Long: "Subscribe to a podcast by its feed URL. A private feed's URL carries a token or a password, " +
			"so it stays off the command line: with - in place of the URL, gofi asks for it without showing " +
			"it, and keeps it in the secrets store. A URL with a user name or a query string is private, and " +
			"so is one added with --private, for a feed whose token is in its path. gofi asks for the secrets " +
			"file's passphrase when your credentials live there. A private feed is added while gofi is closed.",
		Example: `  gofi podcast add https://feeds.example.com/song-exploder.xml
  gofi podcast add -
  gofi podcast add - --private`,
		Args: cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			feed := podcastcli.Feed{URL: args[0], Private: addFlags.Private}

			return podcastcli.Add(cmd.Context(), cmd.OutOrStdout(), rootFlags.DataDir, feed, options(cmd))
		},
	}

	addFlags.Bind(cmd.Flags())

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
	var playFlags podcast.PlayFlags

	cmd := &cobra.Command{
		Use:   "play NAME...",
		Short: "Play an episode in the running gofi, where it stopped",
		Long: "Play an episode of a podcast in the running gofi, from where it stopped. --episode names it by " +
			"its number in podcast episodes, 1 for the newest, or its title. Without it, the newest episode " +
			"stopped partway plays, else the newest one not finished.",
		Example: `  gofi podcast play Song Exploder
  gofi podcast play Song Exploder --episode 3`,
		Args: cobra.MinimumNArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			return podcastcli.Play(cmd.Context(), cmd.OutOrStdout(), rootFlags.DataDir, strings.Join(args, " "),
				playFlags.Episode)
		},
	}

	playFlags.Bind(cmd.Flags())

	return cmd
}

// opmlCommands returns podcast import and podcast export.
//
// Parameters:
//   - rootFlags: the root flags.
//
// Returns:
//   - []*cobra.Command: import, then export.
func opmlCommands(rootFlags *root.Flags) []*cobra.Command {
	var exportFlags podcast.ExportFlags

	export := &cobra.Command{
		Use:   "export OPML",
		Short: "Write the podcasts as an OPML subscription list, or to standard output for -",
		Long: "Write the podcasts as an OPML subscription list, which other podcast apps import, readable by " +
			"you only, or to standard output for -. The private feeds are left out and counted. With " +
			"--with-credentials they are written too, with their full URLs from the secrets store, and the " +
			"file then holds their credentials, yours to keep safe.",
		Example: `  gofi podcast export podcasts.opml
  gofi podcast export podcasts.opml --with-credentials`,
		Args: cobra.ExactArgs(1),
		RunE: reading(rootFlags, func(cmd *cobra.Command, args []string, sess *session.Session) error {
			if exportFlags.WithCredentials {
				return podcastcli.ExportWithCredentials(cmd.Context(), cmd.OutOrStdout(), sess, args[0], options(cmd))
			}

			return podcastcli.Export(cmd.Context(), cmd.OutOrStdout(), cmd.ErrOrStderr(), sess, args[0])
		}),
	}

	exportFlags.Bind(export.Flags())

	return []*cobra.Command{
		{
			Use:   "import OPML",
			Short: "Subscribe to every podcast of an OPML subscription list",
			Long: "Subscribe to every podcast of an OPML subscription list, such as another podcast app exports. " +
				"A private feed in the list, whose URL has a user name or a query string, keeps its URL in the " +
				"secrets store, and is added while gofi is closed.",
			Args: cobra.ExactArgs(1),
			RunE: func(cmd *cobra.Command, args []string) error {
				return podcastcli.Import(cmd.Context(), cmd.OutOrStdout(), rootFlags.DataDir, args[0], options(cmd))
			},
		},
		export,
	}
}

// options returns the outside world the podcast commands use: the terminal for the private
// feed's URL and the secrets file's passphrase, which share its input, the credential store the
// settings name, and the error stream for warnings.
//
// Parameters:
//   - cmd: the running command, whose error stream shows questions and warnings.
//
// Returns:
//   - *podcastcli.Options: the options.
func options(cmd *cobra.Command) *podcastcli.Options {
	ask := secrets.TerminalAsker(os.Stdin, cmd.ErrOrStderr())

	return &podcastcli.Options{Secrets: podcastcli.OpenSecrets(ask), Ask: ask, Warn: cmd.ErrOrStderr()}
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
