// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package source

import (
	"errors"
	"fmt"
	"os"

	"github.com/spf13/cobra"

	"github.com/nicholas-fedor/gofi/internal/httpx"
	"github.com/nicholas-fedor/gofi/internal/secrets"
	"github.com/nicholas-fedor/gofi/internal/session"
	"github.com/nicholas-fedor/gofi/internal/sources/accounts"
	"github.com/nicholas-fedor/gofi/internal/sources/soundcloud"
	"github.com/nicholas-fedor/gofi/internal/ui/cli/flags/root"
	"github.com/nicholas-fedor/gofi/internal/ui/cli/flags/source"
	"github.com/nicholas-fedor/gofi/internal/ui/cli/sourcecli"
)

// Argument counts of the source commands.
const (
	// addArgs is how many arguments source add subsonic takes: the name and the URL.
	addArgs = 2
	// searchArgs is how many arguments source search takes: the name, and on or off.
	searchArgs = 2
)

// NewCommand returns the source command.
//
// Parameters:
//   - rootFlags: the root flags, whose data directory names the session.
//   - connector: builds the music servers source test logs in to.
//
// Returns:
//   - *cobra.Command: the command.
func NewCommand(rootFlags *root.Flags, connector accounts.Connector) *cobra.Command {
	cmd := &cobra.Command{
		Use:   "source",
		Short: "Add, edit, list, test and remove music servers, YouTube and SoundCloud, and choose what search asks",
		Args:  cobra.NoArgs,
	}

	add := &cobra.Command{
		Use:   "add",
		Short: "Add a music server",
		Args:  cobra.NoArgs,
	}

	add.AddCommand(
		addSubsonicCommand(rootFlags), addJellyfinCommand(rootFlags), addPlexCommand(rootFlags),
		addYouTubeCommand(rootFlags), addSoundCloudCommand(rootFlags),
	)

	cmd.AddCommand(
		add,
		editCommand(rootFlags),
		&cobra.Command{
			Use:   "list",
			Short: "List the music servers",
			Args:  cobra.NoArgs,
			RunE: reading(rootFlags, func(cmd *cobra.Command, _ []string, sess *session.Session) error {
				return sourcecli.List(cmd.Context(), cmd.OutOrStdout(), sess)
			}),
		},
		testCommand(rootFlags, connector),
		&cobra.Command{
			Use:   "remove NAME",
			Short: "Remove a music server, its credentials and its songs in the queue",
			Args:  cobra.ExactArgs(1),
			RunE: withSession(rootFlags, sourcecli.ErrRemoveWhileRunning,
				func(cmd *cobra.Command, args []string, sess *session.Session) error {
					return sourcecli.Remove(cmd.Context(), cmd.OutOrStdout(), sess, args[0], options(cmd, sess))
				},
			),
		},
		&cobra.Command{
			Use:     "search NAME on|off",
			Short:   "Put a music server, or local for the music folders, in search or leave it out",
			Example: "  gofi source search plex off\n  gofi source search local on",
			Args:    cobra.ExactArgs(searchArgs),
			RunE: func(cmd *cobra.Command, args []string) error {
				return sourcecli.Search(cmd.Context(), cmd.OutOrStdout(), rootFlags.DataDir, args[0], args[1])
			},
		},
	)

	return cmd
}

// addSubsonicCommand returns source add subsonic.
//
// Parameters:
//   - rootFlags: the root flags.
//
// Returns:
//   - *cobra.Command: the command.
func addSubsonicCommand(rootFlags *root.Flags) *cobra.Command {
	var addFlags source.AddFlags

	cmd := &cobra.Command{
		Use:     "subsonic NAME URL",
		Short:   "Add a Navidrome or other Subsonic-compatible server",
		Example: "  gofi source add subsonic home https://music.example.com --user nick",
		Args:    cobra.ExactArgs(addArgs),
		RunE: adding(rootFlags, func(cmd *cobra.Command, args []string, sess *session.Session) error {
			login := sourcecli.SubsonicLogin{User: addFlags.User, APIKey: addFlags.APIKey}

			return sourcecli.AddSubsonic(cmd.Context(), cmd.OutOrStdout(), sess, args[0], args[1], login,
				options(cmd, sess))
		}),
	}

	addFlags.Bind(cmd.Flags())

	return cmd
}

// addJellyfinCommand returns source add jellyfin.
//
// Parameters:
//   - rootFlags: the root flags.
//
// Returns:
//   - *cobra.Command: the command.
func addJellyfinCommand(rootFlags *root.Flags) *cobra.Command {
	var jellyfinFlags source.JellyfinFlags

	cmd := &cobra.Command{
		Use:   "jellyfin NAME URL",
		Short: "Add a Jellyfin server, with a password or a Quick Connect code",
		Example: "  gofi source add jellyfin den https://jellyfin.example.com --user nick\n" +
			"  gofi source add jellyfin den https://jellyfin.example.com --quick-connect",
		Args: cobra.ExactArgs(addArgs),
		RunE: adding(rootFlags, func(cmd *cobra.Command, args []string, sess *session.Session) error {
			login := sourcecli.JellyfinLogin{
				User: jellyfinFlags.User, Poll: 0, Wait: 0, QuickConnect: jellyfinFlags.QuickConnect,
			}

			return sourcecli.AddJellyfin(cmd.Context(), cmd.OutOrStdout(), sess, args[0], args[1], &login,
				options(cmd, sess))
		}),
	}

	jellyfinFlags.Bind(cmd.Flags())

	return cmd
}

// addPlexCommand returns source add plex.
//
// Parameters:
//   - rootFlags: the root flags.
//
// Returns:
//   - *cobra.Command: the command.
func addPlexCommand(rootFlags *root.Flags) *cobra.Command {
	var plexFlags source.PlexFlags

	cmd := &cobra.Command{
		Use:     "plex NAME",
		Short:   "Add a Plex Media Server, approving gofi on plex.tv",
		Example: "  gofi source add plex den\n  gofi source add plex den --server \"Living Room\"",
		Args:    cobra.ExactArgs(1),
		RunE: adding(rootFlags, func(cmd *cobra.Command, args []string, sess *session.Session) error {
			login := sourcecli.PlexLogin{Server: plexFlags.Server, TV: "", Poll: 0, Wait: 0}

			return sourcecli.AddPlex(cmd.Context(), cmd.OutOrStdout(), sess, args[0], login, options(cmd, sess))
		}),
	}

	plexFlags.Bind(cmd.Flags())

	return cmd
}

// addYouTubeCommand returns source add youtube.
//
// Parameters:
//   - rootFlags: the root flags.
//
// Returns:
//   - *cobra.Command: the command.
func addYouTubeCommand(rootFlags *root.Flags) *cobra.Command {
	var youTubeFlags source.YouTubeFlags

	cmd := &cobra.Command{
		Use:   "youtube [NAME]",
		Short: "Turn on YouTube and YouTube Music, played through the yt-dlp you install",
		Long: "Turn on YouTube and YouTube Music, played through the yt-dlp you install, which needs a " +
			"JavaScript runtime such as Deno. gofi doctor checks both. The source is called YouTube unless " +
			"you name it, and shows in gofi from its next start. gofi source remove YouTube turns it off.\n\n" +
			"With no flag, gofi reads YouTube as an anonymous viewer and keeps no credentials. " +
			"--cookies-from-browser has yt-dlp read your YouTube session from a browser for your playlists, " +
			"searches and playback, and gofi keeps only the browser and profile names. --google lists your " +
			"playlists through the YouTube Data API with your own Google Cloud OAuth client of the TVs and " +
			"Limited Input devices type: gofi asks for its client ID and secret on the terminal, shows a code to " +
			"enter at google.com/device, and keeps the client and the refresh token in the secrets store. " +
			"Search and playback stay anonymous with a Google account alone. With both, your playlists list " +
			"through the API, and Watch later, History, search and playback read the browser's session.",
		Example: "  gofi source add youtube\n  gofi source add youtube --cookies-from-browser firefox\n" +
			"  gofi source add youtube --google\n  gofi source add youtube --cookies-from-browser brave --google",
		Args: cobra.MaximumNArgs(1),
		RunE: withSession(rootFlags, sourcecli.ErrAddYouTubeWhileRunning,
			func(cmd *cobra.Command, args []string, sess *session.Session) error {
				name := ""
				if len(args) > 0 {
					name = args[0]
				}

				login := sourcecli.YouTubeLogin{
					Cookies: youTubeFlags.Cookies, Poll: 0, Wait: 0, Google: youTubeFlags.Google,
				}

				return sourcecli.AddYouTube(cmd.Context(), cmd.OutOrStdout(), sess, name, &login, options(cmd, sess))
			},
		),
	}

	youTubeFlags.Bind(cmd.Flags())

	return cmd
}

// testCommand returns source test.
//
// Parameters:
//   - rootFlags: the root flags.
//   - connector: builds the music servers it logs in to.
//
// Returns:
//   - *cobra.Command: the command.
func testCommand(rootFlags *root.Flags, connector accounts.Connector) *cobra.Command {
	return &cobra.Command{
		Use:   "test NAME",
		Short: "Log in to a source with its stored credentials",
		Long: "Log in to a source with its stored credentials. It runs beside a running gofi, apart from a " +
			"SoundCloud source, whose test renews its sign-in and so needs gofi to be quit first.",
		Args: cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			return sourcecli.TestSource(cmd.Context(), cmd.OutOrStdout(), rootFlags.DataDir, args[0],
				func(sess *session.Session) *sourcecli.Options {
					opts := options(cmd, sess)

					opts.Connector = connector

					return opts
				})
		},
	}
}

// addSoundCloudCommand returns source add soundcloud.
//
// Parameters:
//   - rootFlags: the root flags.
//
// Returns:
//   - *cobra.Command: the command.
func addSoundCloudCommand(rootFlags *root.Flags) *cobra.Command {
	return &cobra.Command{
		Use:   "soundcloud [NAME]",
		Short: "Add your SoundCloud account, through your own SoundCloud app",
		Long: "Add your SoundCloud account through SoundCloud's API, with your own app, which you register at " +
			"soundcloud.com/you/apps and SoundCloud reviews. Register " + soundcloud.RedirectURI + " as its " +
			"redirect URI. gofi asks for the app's client ID and secret on the terminal, never as flags, prints a " +
			"link to sign in, and keeps the client and the account's refresh token in the secrets store. When the " +
			"browser runs on this machine, gofi finishes the sign-in once it reaches " + soundcloud.RedirectURI +
			". When it runs on another machine, such as over SSH, paste the address it ended on. The source is " +
			"called SoundCloud unless you name it, and shows in gofi from its next start.",
		Example: "  gofi source add soundcloud\n  gofi source add soundcloud work",
		Args:    cobra.MaximumNArgs(1),
		RunE: adding(rootFlags, func(cmd *cobra.Command, args []string, sess *session.Session) error {
			name := ""
			if len(args) > 0 {
				name = args[0]
			}

			login := sourcecli.SoundCloudLogin{Listen: "", Wait: 0}

			return sourcecli.AddSoundCloud(cmd.Context(), cmd.OutOrStdout(), sess, name, &login, options(cmd, sess))
		}),
	}
}

// options returns the outside world the source commands use: the terminal for questions, the
// credential store the settings name, an HTTP client, and the yt-dlp a YouTube source runs. Its
// connector knows no server kind, since only source test connects to servers, and it sets its
// own.
//
// Parameters:
//   - cmd: the running command, whose error stream shows questions.
//   - sess: the session.
//
// Returns:
//   - *sourcecli.Options: the options.
func options(cmd *cobra.Command, sess *session.Session) *sourcecli.Options {
	ask := secrets.TerminalAsker(os.Stdin, cmd.ErrOrStderr())
	client := httpx.NewClient()

	return &sourcecli.Options{
		Secrets: sourcecli.OpenSecrets(sess, ask), Ask: ask, HTTP: client, Ytdlp: sourcecli.FindYtdlp,
		YouTube: sourcecli.ConnectYouTube(client), Connector: accounts.Connector{},
	}
}

// adding opens the session for the length of one source add command, which handles credentials,
// so it is refused while gofi runs with [sourcecli.ErrAddWhileRunning].
//
// Parameters:
//   - rootFlags: the root flags.
//   - run: the command body.
//
// Returns:
//   - func(*cobra.Command, []string) error: the RunE function.
func adding(
	rootFlags *root.Flags, run func(cmd *cobra.Command, args []string, sess *session.Session) error,
) func(*cobra.Command, []string) error {
	return withSession(rootFlags, sourcecli.ErrAddWhileRunning, run)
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
			return fmt.Errorf("source: %w", err)
		}

		return errors.Join(run(cmd, args, sess), sess.Close())
	}
}

// withSession opens the session for the length of one command that handles credentials, as
// [sourcecli.Open] does.
//
// Parameters:
//   - rootFlags: the root flags.
//   - refusal: the error while gofi runs.
//   - run: the command body.
//
// Returns:
//   - func(*cobra.Command, []string) error: the RunE function.
func withSession(
	rootFlags *root.Flags, refusal error, run func(cmd *cobra.Command, args []string, sess *session.Session) error,
) func(*cobra.Command, []string) error {
	return func(cmd *cobra.Command, args []string) error {
		sess, err := sourcecli.Open(cmd.Context(), rootFlags.DataDir, refusal)
		if err != nil {
			return err //nolint:wrapcheck // The error names the command or says what to do.
		}

		return errors.Join(run(cmd, args, sess), sess.Close())
	}
}
