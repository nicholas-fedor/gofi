// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package source

import (
	"github.com/spf13/pflag"
)

// AddFlags contains the flags of source add.
type AddFlags struct {
	// User is the account name on the server.
	User string
	// APIKey logs in with an API key instead of a password.
	APIKey bool
}

// JellyfinFlags holds the flags of source add jellyfin.
type JellyfinFlags struct {
	// User is the account name, for a password login.
	User string
	// QuickConnect signs in with a code approved in Jellyfin instead of a password.
	QuickConnect bool
}

// PlexFlags contains the flags of source add plex.
type PlexFlags struct {
	// Server names the server to add when the account has several.
	Server string
}

// YouTubeFlags holds the flags of source add youtube, which choose how it reaches the user's
// account, one way or both. Neither carries a secret: the browser and profile name where yt-dlp
// reads cookies, and a Google account's client ID and secret are asked for on the terminal.
type YouTubeFlags struct {
	// Cookies is the browser, and the profile, whose cookies yt-dlp reads, as BROWSER[:PROFILE].
	Cookies string
	// Google signs in to a Google account through the user's own OAuth client.
	Google bool
}

// The flags of source add youtube.
const (
	// CookiesFlag names the flag that reads a browser's cookies.
	CookiesFlag = "cookies-from-browser"
	// GoogleFlag names the flag that signs in to a Google account.
	GoogleFlag = "google"
)

// Bind attaches the source add flags to the provided flag set.
func (af *AddFlags) Bind(flags *pflag.FlagSet) {
	af.BindUser(flags)
	// --api-key: Log in with an API key.
	flags.BoolVarP(&af.APIKey, "api-key", "", false, "Log in with an API key instead of a password")
}

// BindUser attaches only the user flag, for servers that log in with a password alone.
func (af *AddFlags) BindUser(flags *pflag.FlagSet) {
	// --user, -u: The account name on the server.
	flags.StringVarP(&af.User, "user", "u", "", "Account name on the server")
}

// Bind attaches the source add plex flags to the provided flag set.
func (pf *PlexFlags) Bind(flags *pflag.FlagSet) {
	// --server: The server to add when the account has several.
	flags.StringVarP(&pf.Server, "server", "", "", "Server to add when the Plex account has several")
}

// Bind registers the YouTube flags: a browser's cookies, a Google account, or both.
//
// Parameters:
//   - flags: the command's flag set.
func (yf *YouTubeFlags) Bind(flags *pflag.FlagSet) {
	flags.StringVarP(&yf.Cookies, CookiesFlag, "", "",
		"Have yt-dlp read your YouTube session from a browser, as BROWSER[:PROFILE], such as firefox or "+
			"chrome:\"Profile 1\"")
	flags.BoolVarP(&yf.Google, GoogleFlag, "", false,
		"List your playlists through a Google account, with your own OAuth client of the TVs and Limited Input "+
			"devices type, whose ID and secret are asked for. With --cookies-from-browser, Watch later, History, "+
			"search and playback read the browser's session")
}

// Bind registers the Jellyfin flags: the user of a password login, and Quick Connect.
//
// Parameters:
//   - flags: the command's flag set.
func (jf *JellyfinFlags) Bind(flags *pflag.FlagSet) {
	flags.StringVarP(&jf.User, "user", "u", "", "Account name on the server, for a password login")
	flags.BoolVarP(&jf.QuickConnect, "quick-connect", "", false,
		"Sign in with a code you approve in Jellyfin's Quick Connect instead of a password")
}
