// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package browsers

import (
	"errors"
	"fmt"
	"slices"
	"strings"
	"unicode"
)

// Cookies names the browser and the profile whose YouTube session yt-dlp reads. Neither is a
// secret, and the cookies go from the browser to yt-dlp without passing through gofi.
type Cookies struct {
	// Browser is the browser by the name yt-dlp knows it, such as "firefox".
	Browser string
	// Profile is the name or path of the browser profile, or "" for the one the browser used last.
	Profile string
}

// containerMark separates a Firefox container from the profile in yt-dlp's browser option.
const containerMark = "::"

var (
	// ErrUnknown is returned for a browser gofi does not read cookies from.
	ErrUnknown = errors.New("gofi reads cookies from brave, chrome, chromium, edge, firefox, floorp, librewolf, " +
		"opera, safari, vivaldi, waterfox, whale or zen")
	// ErrBadProfile is returned for a browser profile that starts with a dash, or contains a
	// control character or yt-dlp's container mark of two colons.
	ErrBadProfile = errors.New("a browser profile cannot start with a dash, or hold control characters or a :: mark")
	// errForkProfilePath is returned for a Firefox fork's profile given as a path. gofi finds a
	// fork's profiles itself, by the names its profiles.ini gives them.
	errForkProfilePath = errors.New("a Firefox fork's profile is a name its profiles.ini gives, not a path")
)

// NewCookies checks a browser and a profile that yt-dlp reads cookies from.
//
// The browser is one of [Names] or one of [Forks]. The profile of one of [Names] is a name or a
// path as yt-dlp takes it. A fork's profile is a name its profiles.ini gives.
//
// Parameters:
//   - browser: the browser, in any case, such as Firefox.
//   - profile: the profile, or "" for the one the browser used last. For a fork, "" is the one it
//     opens by default.
//
// Returns:
//   - Cookies: the browser in lower case, and the profile without its surrounding space.
//   - error: [ErrUnknown], [ErrBadProfile], or a refusal of a fork profile given as a path.
func NewCookies(browser, profile string) (Cookies, error) {
	browser = strings.ToLower(strings.TrimSpace(browser))

	fork := slices.Contains(forks, browser)
	if !fork && !slices.Contains(browsers, browser) {
		return Cookies{}, fmt.Errorf("%w, not %q", ErrUnknown, browser)
	}

	profile = strings.TrimSpace(profile)

	bad := strings.HasPrefix(profile, "-") || strings.Contains(profile, containerMark) ||
		strings.ContainsFunc(profile, unicode.IsControl)
	if bad {
		return Cookies{}, ErrBadProfile
	}

	if fork && strings.ContainsAny(profile, `/\`) {
		return Cookies{}, errForkProfilePath
	}

	return Cookies{Browser: browser, Profile: profile}, nil
}

// ParseCookies reads a browser and a profile as yt-dlp's option writes them, BROWSER[:PROFILE].
// Only the first colon separates them, so a profile path such as "C:\Users\me" keeps its own.
//
// Parameters:
//   - spec: the browser and profile, such as "firefox" or "chrome:Profile 1".
//
// Returns:
//   - Cookies: the browser and profile.
//   - error: [ErrUnknown] or [ErrBadProfile].
func ParseCookies(spec string) (Cookies, error) {
	browser, profile, _ := strings.Cut(spec, ":")

	return NewCookies(browser, profile)
}

// Clone copies a browser and profile. A change to the original does not change the copy a
// sign-in keeps.
//
// Parameters:
//   - cookies: the browser and profile, or nil.
//
// Returns:
//   - *Cookies: a copy, or nil for nil.
func Clone(cookies *Cookies) *Cookies {
	if cookies == nil {
		return nil
	}

	kept := *cookies

	return &kept
}

// Spec writes the browser and profile as yt-dlp's option reads them.
//
// Returns:
//   - string: the browser and profile, such as "firefox" or "chrome:Profile 1".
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
	summary := "cookies from " + Title(c.Browser)
	if c.Profile != "" {
		summary += " (" + c.Profile + ")"
	}

	return summary
}
