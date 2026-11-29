// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package login

import (
	"errors"
	"fmt"
	"slices"
	"strings"

	"github.com/nicholas-fedor/gofi/internal/accounts"
	"github.com/nicholas-fedor/gofi/internal/format"
	"github.com/nicholas-fedor/gofi/internal/secrets"
	"github.com/nicholas-fedor/gofi/internal/signin"
	"github.com/nicholas-fedor/gofi/internal/source/youtube/browsers"
)

// Mode names the ways a YouTube source reaches the user's account, as the dialogs offer them.
type Mode int

// Login is how a YouTube account signs in, as the database records it: through a browser's
// cookies, through a Google account, through both, or through neither, as an anonymous viewer.
// It holds no secret, so the Sources view shows it without the secrets store.
type Login struct {
	// Cookies are the browser and profile yt-dlp reads the user's YouTube session from, or nil
	// for a source that reads no browser's cookies.
	Cookies *browsers.Cookies
	// Channel is the name of the Google account's YouTube channel, or "" without a Google
	// account or for an account that has no channel.
	Channel string
	// Google reports whether the source reads the library through the YouTube Data API with the
	// user's own OAuth client, whose credentials the secrets store keeps.
	Google bool
}

// The fields of a YouTube sign-in and edit beyond its credentials, and the values that turn its
// Google account on and off.
const (
	// FieldBrowser is the browser yt-dlp reads cookies from, or "" for none. An edit or a
	// sign-in again that leaves it out keeps the source's cookies.
	FieldBrowser = "browser"
	// FieldProfile is the browser's profile, or "" for its default one.
	FieldProfile = "profile"
	// FieldGoogle is on to use the Google account a source keeps, or off to keep it unused. An
	// edit that leaves it out keeps the source's choice.
	FieldGoogle = "use-google"
	// GoogleOn turns the Google account on, as [FieldGoogle]'s value.
	GoogleOn = "on"
	// GoogleOff keeps the Google account unused, as [FieldGoogle]'s value.
	GoogleOff = "off"
	// GoogleForget leaves the Google account and deletes its client and refresh token, as
	// [FieldGoogle]'s value.
	GoogleForget = "forget"
)

// The ways a YouTube source reaches the user's account.
const (
	// ModeNone reads YouTube as an anonymous viewer: search, links and public playlists, with no
	// playlists of the user's own.
	ModeNone Mode = iota + 1
	// ModeCookies has yt-dlp read the user's YouTube session from a browser, for every run: the
	// library, search and playback.
	ModeCookies
	// ModeGoogle reads the library through the YouTube Data API with the user's own OAuth
	// client. It searches and plays as an anonymous viewer, since yt-dlp cannot sign in with
	// OAuth.
	ModeGoogle
	// ModeBoth reads the playlists through the Data API, and Watch later, History, search and
	// playback through the browser's cookies.
	ModeBoth
)

// What a YouTube account records.
const (
	// extraMode is the account detail that names the ways: cookies, google, both joined by a plus
	// sign, or none at all.
	extraMode = "mode"
	// extraBrowser is the account detail that names the browser that cookies are read from, which
	// the edit field of the same name sets.
	extraBrowser = FieldBrowser
	// extraProfile is the account detail that names the browser profile, when there is one, which
	// the edit field of the same name sets.
	extraProfile = FieldProfile
	// modeCookies is the part of the mode detail that names browser cookies, as the sign-in method
	// does.
	modeCookies = signin.MethodCookies
	// modeGoogle is the part of the mode detail that names a Google account, as the sign-in method
	// does.
	modeGoogle = signin.MethodGoogle
	// modeJoin joins the parts of the mode detail, such as cookies+google.
	modeJoin = "+"
	// summaryJoin joins the parts of a sign-in's summary.
	summaryJoin = " · "
)

var (
	// errBadLogin is returned for an account whose recorded sign-in gofi does not know.
	errBadLogin = errors.New("the YouTube source records a sign-in gofi does not know")
	// errOtherKind is returned for an account of another kind, which records no YouTube sign-in.
	errOtherKind = errors.New("the source is no YouTube source")
)

// Of reads how a YouTube account signs in from what the database records of it. The mode
// detail holds cookies, google, or both joined by a plus sign, so an account that records one
// way reads as it always has.
//
// Parameters:
//   - acct: the account.
//
// Returns:
//   - Login: the sign-in.
//   - error: a failure for an account of another kind, [errBadLogin], [browsers.ErrUnknown] or
//     [browsers.ErrBadProfile].
func Of(acct *accounts.Account) (Login, error) {
	login := Login{Cookies: nil, Channel: "", Google: false}

	if acct.Kind != accounts.KindYouTube {
		return login, fmt.Errorf("%w: %s", errOtherKind, acct.Name)
	}

	mode := acct.Extra[extraMode]
	if mode == "" {
		return login, nil
	}

	parts := strings.Split(mode, modeJoin)

	for i, part := range parts {
		if slices.Contains(parts[:i], part) {
			return Login{}, badLogin(acct, mode)
		}

		switch part {
		case modeCookies:
			cookies, err := browsers.NewCookies(acct.Extra[extraBrowser], acct.Extra[extraProfile])
			if err != nil {
				return Login{}, fmt.Errorf("read %s: %w", acct.Name, err)
			}

			login.Cookies = &cookies
		case modeGoogle:
			login.Channel, login.Google = acct.User, true
		default:
			return Login{}, badLogin(acct, mode)
		}
	}

	return login, nil
}

// Extra returns the account details that record the sign-in, the ways in a fixed order.
//
// Returns:
//   - map[string]string: the details, empty with no account.
func (l Login) Extra() map[string]string {
	extra := map[string]string{}

	var modes []string

	if l.Cookies != nil {
		modes = append(modes, modeCookies)
		extra[extraBrowser] = l.Cookies.Browser

		if l.Cookies.Profile != "" {
			extra[extraProfile] = l.Cookies.Profile
		}
	}

	if l.Google {
		modes = append(modes, modeGoogle)
	}

	if len(modes) > 0 {
		extra[extraMode] = strings.Join(modes, modeJoin)
	}

	return extra
}

// Mode names the ways the sign-in reaches the account.
//
// Returns:
//   - Mode: [ModeNone], [ModeCookies], [ModeGoogle] or [ModeBoth].
func (l Login) Mode() Mode {
	switch {
	case l.Cookies != nil && l.Google:
		return ModeBoth
	case l.Cookies != nil:
		return ModeCookies
	case l.Google:
		return ModeGoogle
	default:
		return ModeNone
	}
}

// Summary describes the sign-in as the Sources view and the source test show it.
//
// Returns:
//   - string: such as no account, cookies from Firefox, cookies from Chrome (Profile 1),
//     Google account · nick, or cookies from Brave · Google account · nick.
func (l Login) Summary() string {
	var parts []string

	if l.Cookies != nil {
		parts = append(parts, l.Cookies.Summary())
	}

	if l.Google {
		parts = append(parts, "Google account")

		if l.Channel != "" {
			parts = append(parts, l.Channel)
		}
	}

	if len(parts) == 0 {
		return "no account"
	}

	return strings.Join(parts, summaryJoin)
}

// badLogin says that an account records a sign-in gofi does not know.
//
// Parameters:
//   - acct: the account.
//   - mode: what it records.
//
// Returns:
//   - error: [errBadLogin] naming the account and what it records.
func badLogin(acct *accounts.Account, mode string) error {
	return fmt.Errorf("%w: %s records %q", errBadLogin, acct.Name, format.Printable(mode, ""))
}

// KeepsGoogle reports whether the secrets store keeps a Google account's client ID, client
// secret and refresh token for a YouTube source. The account's credential fields record that,
// whether the source uses them now or not.
//
// An account of another kind keeps none, even one whose own credentials share the fields' names,
// as a SoundCloud source's do.
//
// Parameters:
//   - acct: the source.
//
// Returns:
//   - bool: whether every Google credential is kept.
func KeepsGoogle(acct *accounts.Account) bool {
	if acct.Kind != accounts.KindYouTube {
		return false
	}

	for _, field := range GoogleFields() {
		if !slices.Contains(acct.Fields, field) {
			return false
		}
	}

	return true
}

// GoogleFields returns the credential fields of a Google account, which the secrets store keeps.
//
// Returns:
//   - []string: the client ID, the client secret and the refresh token.
func GoogleFields() []string {
	return []string{signin.FieldClientID, signin.FieldClientSecret, signin.FieldRefreshToken}
}

// CookiesInputs returns the inputs of a sign-in or an edit, with no credentials yet. The inputs
// read cookies from the browser and profile cookies names, or read none.
//
// Parameters:
//   - cookies: the browser and profile, or nil for none.
//
// Returns:
//   - *signin.Inputs: the inputs, whose Secrets take a Google account's client.
func CookiesInputs(cookies *browsers.Cookies) *signin.Inputs {
	text := map[string]string{FieldBrowser: ""}
	if cookies != nil {
		text[FieldBrowser], text[FieldProfile] = cookies.Browser, cookies.Profile
	}

	return &signin.Inputs{Text: text, Secrets: map[string]secrets.Secret{}, SignInAgain: false}
}
