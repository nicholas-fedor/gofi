// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package source

import (
	"github.com/spf13/pflag"
)

// AddFlags holds the flags of the source add subcommands, each of which binds its own. None
// carries a secret. Passwords, API keys and a client's ID and secret are asked for on the
// terminal. The browser and profile only name where yt-dlp reads cookies.
type AddFlags struct {
	// User is the account name on a server, for a password login.
	User string
	// Server names the Plex server to add when the account has several.
	Server string
	// Cookies is the browser, and the profile, whose cookies yt-dlp reads, as BROWSER[:PROFILE].
	Cookies string
	// APIKey logs in to a Subsonic server with an API key instead of a password.
	APIKey bool
	// QuickConnect signs in to a Jellyfin server with a code approved in Jellyfin instead of a
	// password.
	QuickConnect bool
	// Google signs a YouTube source in to a Google account through the user's own OAuth client.
	Google bool
}

// The flags of "source add youtube", which source edit takes too.
const (
	// CookiesFlag names the flag that reads a browser's cookies.
	CookiesFlag = "cookies-from-browser"
	// GoogleFlag names the flag that signs in to a Google account.
	GoogleFlag = "google"
)

// BindJellyfin registers the flags of "source add jellyfin": the user of a password login, and
// Quick Connect.
//
// Parameters:
//   - flags: the command's flag set.
func (af *AddFlags) BindJellyfin(flags *pflag.FlagSet) {
	flags.StringVarP(&af.User, "user", "u", "", "Account name on the server, for a password login")
	flags.BoolVarP(&af.QuickConnect, "quick-connect", "", false,
		"Sign in with a code you approve in Jellyfin's Quick Connect instead of a password")
}

// BindPlex registers the flag of source add plex: the server to add.
//
// Parameters:
//   - flags: the command's flag set.
func (af *AddFlags) BindPlex(flags *pflag.FlagSet) {
	flags.StringVarP(&af.Server, "server", "", "", "Server to add when the Plex account has several")
}

// BindSubsonic registers the flags of source add subsonic: the user, and an API key.
//
// Parameters:
//   - flags: the command's flag set.
func (af *AddFlags) BindSubsonic(flags *pflag.FlagSet) {
	flags.StringVarP(&af.User, "user", "u", "", "Account name on the server")
	flags.BoolVarP(&af.APIKey, "api-key", "", false, "Sign in with an API key instead of a password")
}

// BindYouTube registers the flags of "source add youtube": a browser's cookies, a Google account,
// or both.
//
// Parameters:
//   - flags: the command's flag set.
func (af *AddFlags) BindYouTube(flags *pflag.FlagSet) {
	flags.StringVarP(&af.Cookies, CookiesFlag, "", "",
		"Have yt-dlp read your YouTube session from a browser, as BROWSER[:PROFILE], such as firefox or "+
			"chrome:\"Profile 1\"")
	flags.BoolVarP(&af.Google, GoogleFlag, "", false,
		"List your playlists through a Google account, with your own OAuth client of the TVs and Limited Input "+
			"devices type, whose ID and secret are asked for. With --cookies-from-browser, Watch later, History, "+
			"search and playback read the browser's session")
}
