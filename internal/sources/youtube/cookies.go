// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package youtube

import (
	"errors"
	"fmt"
	"slices"
	"strings"
	"unicode"
)

// Cookies names the browser, and the profile, whose YouTube session yt-dlp reads. Neither is a
// secret, and the cookies themselves never pass through gofi.
type Cookies struct {
	// Browser is the browser by the name yt-dlp knows it, such as firefox.
	Browser string
	// Profile is the name or path of the browser profile, or "" for the one the browser used
	// last.
	Profile string
}

// containerMark separates a Firefox container from the profile in yt-dlp's browser option.
const containerMark = "::"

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

// Summary describes the browser and profile as the sign-in's summary shows them.
//
// Returns:
//   - string: such as cookies from Firefox, or cookies from Chrome (Profile 1).
func (c Cookies) Summary() string {
	summary := "cookies from " + BrowserTitle(c.Browser)
	if c.Profile != "" {
		summary += " (" + c.Profile + ")"
	}

	return summary
}

// copyCookies copies a browser and profile, so a sign-in keeps its own.
//
// Parameters:
//   - cookies: the browser and profile, or nil.
//
// Returns:
//   - *Cookies: a copy, or nil for nil.
func copyCookies(cookies *Cookies) *Cookies {
	if cookies == nil {
		return nil
	}

	kept := *cookies

	return &kept
}
