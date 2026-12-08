// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package source

import (
	"github.com/spf13/pflag"
)

// EditFlags holds the flags of source edit. None carries a secret: --password asks for the
// password on the terminal.
type EditFlags struct {
	// Name is the source's new name, or "" to keep it.
	Name string
	// URL is the server's new address, or "" to keep it.
	URL string
	// User is the new account name on the server, or "" to keep it.
	User string
	// Cookies is the browser, and the profile, whose cookies yt-dlp reads, written as
	// BROWSER[:PROFILE]. It is "" to keep the sign-in.
	Cookies string
	// Password asks for a new password on the terminal.
	Password bool
	// QuickConnect signs in to Jellyfin again with a code approved in Jellyfin.
	QuickConnect bool
	// Google signs a YouTube source in to a Google account through the user's own OAuth client.
	Google bool
	// NoGoogle has a YouTube source stop using its Google account, keeping its client and
	// refresh token.
	NoGoogle bool
	// ForgetGoogle has a YouTube source leave its Google account and delete its client and
	// refresh token.
	ForgetGoogle bool
	// NoCookies has a YouTube source stop reading a browser's cookies.
	NoCookies bool
	// NoAccount has a YouTube source read YouTube as an anonymous viewer.
	NoAccount bool
	// SignIn signs a YouTube source in to its Google account again, or a SoundCloud source in
	// again.
	SignIn bool
}

// The flags of source edit.
const (
	// nameFlag names the flag that renames the source.
	nameFlag = "name"
	// urlFlag names the flag that changes the server's address.
	urlFlag = "url"
	// userFlag names the flag that changes the account name.
	userFlag = "user"
	// PasswordFlag names the flag that prompts for a new password.
	PasswordFlag = "password"
	// QuickConnectFlag names the flag that signs in to Jellyfin with a Quick Connect code.
	QuickConnectFlag = "quick-connect"
	// NoAccountFlag names the flag that has a YouTube source read YouTube as an anonymous
	// viewer.
	NoAccountFlag = "no-account"
	// NoGoogleFlag names the flag that has a YouTube source stop using its Google account.
	NoGoogleFlag = "no-google"
	// ForgetGoogleFlag names the flag that has a YouTube source forget its Google account.
	ForgetGoogleFlag = "forget-google"
	// NoCookiesFlag names the flag that has a YouTube source stop reading a browser's cookies.
	NoCookiesFlag = "no-cookies"
	// signInFlag names the flag that signs a YouTube or SoundCloud source in again.
	signInFlag = "sign-in"
)

// Bind registers the source edit flags.
//
// Parameters:
//   - flags: the command's flag set.
func (ef *EditFlags) Bind(flags *pflag.FlagSet) {
	flags.StringVarP(&ef.Name, nameFlag, "", "", "New name for the source")
	flags.StringVarP(&ef.URL, urlFlag, "", "", "New server address, for Subsonic and Jellyfin servers")
	flags.StringVarP(&ef.User, userFlag, "u", "", "New account name on the server, for Subsonic and Jellyfin servers")
	flags.BoolVarP(&ef.Password, PasswordFlag, "", false,
		"Ask for a new password on the terminal, for Subsonic and Jellyfin servers")
	flags.BoolVarP(&ef.QuickConnect, QuickConnectFlag, "", false,
		"Sign in to a Jellyfin server again with a code you approve in its Quick Connect")
	flags.StringVarP(&ef.Cookies, CookiesFlag, "", "",
		"Have a YouTube source read your YouTube session from a browser, as BROWSER[:PROFILE]")
	flags.BoolVarP(&ef.NoCookies, NoCookiesFlag, "", false,
		"Have a YouTube source stop reading a browser's cookies, keeping its Google account")
	flags.BoolVarP(&ef.Google, GoogleFlag, "", false,
		"Have a YouTube source list your playlists through a Google account, keeping its cookies, "+
			"with the sign-in it kept or a new one when it keeps none")
	flags.BoolVarP(&ef.NoGoogle, NoGoogleFlag, "", false,
		"Have a YouTube source stop using its Google account, keeping its client and refresh token for --google")
	flags.BoolVarP(&ef.ForgetGoogle, ForgetGoogleFlag, "", false,
		"Have a YouTube source leave its Google account, deleting its client and refresh token")
	flags.BoolVarP(&ef.NoAccount, NoAccountFlag, "", false,
		"Have a YouTube source read YouTube as an anonymous viewer, keeping a Google sign-in unless --forget-google")
	flags.BoolVarP(&ef.SignIn, signInFlag, "", false,
		"Sign a YouTube source in to Google again, or a SoundCloud source in again, with the client or app it keeps")
}
