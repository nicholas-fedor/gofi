// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package youtube

import (
	"errors"
	"fmt"
	"slices"
	"strings"
	"unicode"

	"github.com/nicholas-fedor/gofi/internal/accounts"
)

// Mode is how a YouTube source reaches the user's account.
type Mode int

// Login is how a YouTube account signs in, as the database records it. It holds no secret, so
// the Sources view shows it without the secrets store.
type Login struct {
	// Cookies are the browser and profile yt-dlp reads the user's YouTube session from, in
	// [ModeCookies].
	Cookies Cookies
	// Channel is the name of the account's YouTube channel in [ModeGoogle], or "" when the
	// account has none.
	Channel string
	// Mode is how the source reaches the account.
	Mode Mode
}

// Cookies names the browser, and the profile, whose YouTube session yt-dlp reads. Neither is a
// secret, and the cookies themselves never pass through gofi.
type Cookies struct {
	// Browser is the browser by the name yt-dlp knows it, such as firefox.
	Browser string
	// Profile is the name or path of the browser profile, or "" for the one the browser used
	// last.
	Profile string
}

// The modes of a YouTube source.
const (
	// ModeNone reads YouTube as an anonymous viewer: search, links and public playlists, with no
	// playlists of the user's own.
	ModeNone Mode = iota + 1
	// ModeCookies has yt-dlp read the user's YouTube session from a browser, for every run: the
	// library, search and playback.
	ModeCookies
	// ModeGoogle reads the library through the YouTube Data API with the user's own OAuth
	// client, and searches and plays as an anonymous viewer, since yt-dlp cannot sign in with
	// OAuth.
	ModeGoogle
)

// What a YouTube account records.
const (
	// extraMode is the account detail that names the mode: cookies, google, or none at all.
	extraMode = "mode"
	// extraBrowser is the account detail that names the browser in cookies mode.
	extraBrowser = "browser"
	// extraProfile is the account detail that names the browser profile, when there is one.
	extraProfile = "profile"
	// modeCookies is the value of extraMode in cookies mode.
	modeCookies = "cookies"
	// modeGoogle is the value of extraMode in Google mode.
	modeGoogle = "google"
	// FieldClientID is the credential field of the OAuth client ID.
	FieldClientID = "client-id"
	// FieldClientSecret is the credential field of the OAuth client secret.
	FieldClientSecret = "client-secret"
	// FieldRefreshToken is the credential field of the Google account's refresh token.
	FieldRefreshToken = "refresh-token"
	// containerMark separates a Firefox container from the profile in yt-dlp's browser option.
	containerMark = "::"
)

var (
	// ErrBadBrowser is returned for a browser gofi does not read cookies from.
	ErrBadBrowser = errors.New("gofi reads cookies from brave, chrome, chromium, edge, firefox, floorp, librewolf, " +
		"opera, safari, vivaldi, waterfox, whale or zen")
	// ErrBadProfile is returned for a browser profile that starts with a dash, or holds a
	// control character or yt-dlp's container mark, ::.
	ErrBadProfile = errors.New("a browser profile cannot start with a dash, or hold control characters or a :: mark")
	// ErrForkProfilePath is returned for a Firefox fork's profile given as a path, since gofi
	// finds a fork's profiles itself, by the names its profiles.ini gives them.
	ErrForkProfilePath = errors.New("a Firefox fork's profile is a name its profiles.ini gives, not a path")
	// ErrBadLogin is returned for an account whose recorded sign-in gofi does not know.
	ErrBadLogin = errors.New("the YouTube source records a sign-in gofi does not know")
)

// NewCookies checks a browser and a profile that yt-dlp reads cookies from: one of [Browsers],
// whose profile is a name or a path as yt-dlp takes it, or one of [Forks], whose profile is a
// name its profiles.ini gives.
//
// Parameters:
//   - browser: the browser, in any case, such as Firefox.
//   - profile: the profile, or "" for the one the browser used last, or for a fork, the one it
//     opens by default.
//
// Returns:
//   - Cookies: the browser in lower case, and the profile without its surrounding space.
//   - error: [ErrBadBrowser], [ErrBadProfile] or [ErrForkProfilePath].
func NewCookies(browser, profile string) (Cookies, error) {
	browser = strings.ToLower(strings.TrimSpace(browser))

	fork := slices.Contains(forks, browser)
	if !fork && !slices.Contains(browsers, browser) {
		return Cookies{}, fmt.Errorf("%w, not %q", ErrBadBrowser, scrubControls(browser))
	}

	profile = strings.TrimSpace(profile)

	bad := strings.HasPrefix(profile, "-") || strings.Contains(profile, containerMark) ||
		strings.ContainsFunc(profile, unicode.IsControl)
	if bad {
		return Cookies{}, ErrBadProfile
	}

	if fork && strings.ContainsAny(profile, `/\`) {
		return Cookies{}, ErrForkProfilePath
	}

	return Cookies{Browser: browser, Profile: profile}, nil
}

// ParseCookies reads a browser and a profile as yt-dlp's option writes them, BROWSER[:PROFILE].
// Only the first colon separates them, so a profile path such as C:\Users\me keeps its own.
//
// Parameters:
//   - spec: such as firefox or chrome:Profile 1.
//
// Returns:
//   - Cookies: the browser and profile.
//   - error: [ErrBadBrowser] or [ErrBadProfile].
func ParseCookies(spec string) (Cookies, error) {
	browser, profile, _ := strings.Cut(spec, ":")

	return NewCookies(browser, profile)
}

// LoginOf reads how a YouTube account signs in from what the database records of it.
//
// Parameters:
//   - acct: the account.
//
// Returns:
//   - Login: the sign-in.
//   - error: [ErrBadLogin], [ErrBadBrowser] or [ErrBadProfile].
func LoginOf(acct *accounts.Account) (Login, error) {
	login := Login{Cookies: Cookies{Browser: "", Profile: ""}, Channel: "", Mode: ModeNone}

	switch mode := acct.Extra[extraMode]; mode {
	case "":
		return login, nil
	case modeCookies:
		cookies, err := NewCookies(acct.Extra[extraBrowser], acct.Extra[extraProfile])
		if err != nil {
			return Login{}, fmt.Errorf("read %s: %w", acct.Name, err)
		}

		login.Cookies, login.Mode = cookies, ModeCookies
	case modeGoogle:
		login.Channel, login.Mode = acct.User, ModeGoogle
	default:
		return Login{}, fmt.Errorf("%w: %s records %q", ErrBadLogin, acct.Name, scrubControls(mode))
	}

	return login, nil
}

// Spec writes the browser and profile as yt-dlp's option reads them.
//
// Returns:
//   - string: such as firefox or chrome:Profile 1.
func (c Cookies) Spec() string {
	if c.Profile == "" {
		return c.Browser
	}

	return c.Browser + ":" + c.Profile
}

// Summary describes the sign-in as the Sources view and the source test show it.
//
// Returns:
//   - string: such as no account, cookies from Firefox, cookies from Chrome (Profile 1), or
//     Google account · nick.
func (l *Login) Summary() string {
	switch l.Mode {
	case ModeCookies:
		summary := "cookies from " + BrowserTitle(l.Cookies.Browser)
		if l.Cookies.Profile != "" {
			summary += " (" + l.Cookies.Profile + ")"
		}

		return summary
	case ModeGoogle:
		if l.Channel == "" {
			return "Google account"
		}

		return "Google account · " + l.Channel
	case ModeNone:
		return "no account"
	default:
		return ""
	}
}

// extra returns the account details that record the sign-in.
//
// Returns:
//   - map[string]string: the details, empty with no account.
func (l *Login) extra() map[string]string {
	switch l.Mode {
	case ModeCookies:
		extra := map[string]string{extraMode: modeCookies, extraBrowser: l.Cookies.Browser}
		if l.Cookies.Profile != "" {
			extra[extraProfile] = l.Cookies.Profile
		}

		return extra
	case ModeGoogle:
		return map[string]string{extraMode: modeGoogle}
	case ModeNone:
		return map[string]string{}
	default:
		return map[string]string{}
	}
}
