// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package source

import (
	"errors"

	"github.com/spf13/cobra"

	"github.com/nicholas-fedor/gofi/internal/session"
	"github.com/nicholas-fedor/gofi/internal/sources/soundcloud"
	"github.com/nicholas-fedor/gofi/internal/ui/cli/flags/root"
	sourceflags "github.com/nicholas-fedor/gofi/internal/ui/cli/flags/source"
	"github.com/nicholas-fedor/gofi/internal/ui/cli/owner"
)

// serverArgs is how many arguments source add subsonic and source add jellyfin take: the name
// and the URL.
const serverArgs = 2

// ErrAddWhileRunning is returned by source add while gofi runs. Credentials never cross gofi's
// socket, so the running gofi's Sources view adds its sources.
var ErrAddWhileRunning = errors.New("already running: add sources from its Sources view, or quit it first")

// addCommand returns source add, which holds one subcommand per kind of source.
//
// Parameters:
//   - rootFlags: the root flags.
//
// Returns:
//   - *cobra.Command: the command.
func addCommand(rootFlags *root.Flags) *cobra.Command {
	cmd := &cobra.Command{
		Use:   "add",
		Short: "Add a music server",
		Args:  cobra.NoArgs,
	}

	cmd.AddCommand(
		addSubsonicCommand(rootFlags), addJellyfinCommand(rootFlags), addPlexCommand(rootFlags),
		addYouTubeCommand(rootFlags), addSoundCloudCommand(rootFlags),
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
	var addFlags sourceflags.AddFlags

	cmd := &cobra.Command{
		Use:     "subsonic NAME URL",
		Short:   "Add a Navidrome or other Subsonic-compatible server",
		Example: "  gofi source add subsonic home https://music.example.com --user nick",
		Args:    cobra.ExactArgs(serverArgs),
		RunE: owner.Locking(rootFlags, ErrAddWhileRunning,
			func(cmd *cobra.Command, args []string, sess *session.Session) error {
				login := subsonicLogin{User: addFlags.User, APIKey: addFlags.APIKey}

				return addSubsonic(cmd.Context(), cmd.OutOrStdout(), sess, args[0], args[1], login,
					newOptions(cmd, sess))
			},
		),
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
	var jellyfinFlags sourceflags.JellyfinFlags

	cmd := &cobra.Command{
		Use:   "jellyfin NAME URL",
		Short: "Add a Jellyfin server, with a password or a Quick Connect code",
		Example: "  gofi source add jellyfin den https://jellyfin.example.com --user nick\n" +
			"  gofi source add jellyfin den https://jellyfin.example.com --quick-connect",
		Args: cobra.ExactArgs(serverArgs),
		RunE: owner.Locking(rootFlags, ErrAddWhileRunning,
			func(cmd *cobra.Command, args []string, sess *session.Session) error {
				login := jellyfinLogin{
					User: jellyfinFlags.User, Poll: 0, Wait: 0, QuickConnect: jellyfinFlags.QuickConnect,
				}

				return addJellyfin(cmd.Context(), cmd.OutOrStdout(), sess, args[0], args[1], &login,
					newOptions(cmd, sess))
			},
		),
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
	var plexFlags sourceflags.PlexFlags

	cmd := &cobra.Command{
		Use:     "plex NAME",
		Short:   "Add a Plex Media Server, approving gofi on plex.tv",
		Example: "  gofi source add plex den\n  gofi source add plex den --server \"Living Room\"",
		Args:    cobra.ExactArgs(1),
		RunE: owner.Locking(rootFlags, ErrAddWhileRunning,
			func(cmd *cobra.Command, args []string, sess *session.Session) error {
				login := plexLogin{Server: plexFlags.Server, TV: "", Poll: 0, Wait: 0}

				return addPlex(cmd.Context(), cmd.OutOrStdout(), sess, args[0], login, newOptions(cmd, sess))
			},
		),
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
	var youTubeFlags sourceflags.YouTubeFlags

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
		RunE: owner.Locking(rootFlags, ErrAddYouTubeWhileRunning,
			func(cmd *cobra.Command, args []string, sess *session.Session) error {
				login := youTubeLogin{Cookies: youTubeFlags.Cookies, Poll: 0, Wait: 0, Google: youTubeFlags.Google}

				return addYouTube(cmd.Context(), cmd.OutOrStdout(), sess, optionalName(args), &login,
					newOptions(cmd, sess))
			},
		),
	}

	youTubeFlags.Bind(cmd.Flags())

	return cmd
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
		RunE: owner.Locking(rootFlags, ErrAddWhileRunning,
			func(cmd *cobra.Command, args []string, sess *session.Session) error {
				login := soundCloudLogin{Listen: "", Wait: 0}

				return addSoundCloud(cmd.Context(), cmd.OutOrStdout(), sess, optionalName(args), &login,
					newOptions(cmd, sess))
			},
		),
	}
}

// optionalName returns the NAME argument of a command whose name is optional.
//
// Parameters:
//   - args: the arguments, at most one.
//
// Returns:
//   - string: the name, or "" for the command's own default.
func optionalName(args []string) string {
	if len(args) == 0 {
		return ""
	}

	return args[0]
}
