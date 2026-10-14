// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package youtube

import (
	"errors"
	"fmt"
	"path/filepath"
	"slices"
	"strings"
	"unicode"
)

// ErrNoProfile is returned when gofi finds no profile of a browser to read cookies from.
var ErrNoProfile = errors.New("no browser profile found")

// resolve writes the browser and profile as yt-dlp's --cookies-from-browser option reads them on
// this computer, for each run, so a profile the user makes or a default they change counts from
// the next run on. The resolved folder lives only in the run's arguments: the account records
// names alone, and no error names a folder.
//
//   - A Firefox fork becomes firefox with its profile's folder, the named profile or the one the
//     install opens by default, from its profiles.ini.
//   - Firefox with a profile its profiles.ini names becomes firefox with that profile's folder.
//     Firefox with no profile, or with one profiles.ini does not name, such as a folder name or
//     a path, goes to yt-dlp as it is, since yt-dlp finds those itself.
//   - Brave, Chrome and Chromium installed only as a flatpak or a snap on Linux become the
//     browser with the user data folder, or the named profile's folder in it, since yt-dlp
//     looks only where the native browser keeps them.
//   - Every other browser goes to yt-dlp as it is.
//
// Parameters:
//   - cookies: the browser and profile, from [NewCookies].
//
// Returns:
//   - string: the option's value, such as firefox:/home/me/.zen/abcd.Default or brave.
//   - error: [ErrNoProfile] for a fork with no such profile, or [ErrBadProfile] for a folder
//     yt-dlp would misread, each naming the browser and never the folder.
func (p *places) resolve(cookies Cookies) (string, error) {
	switch familyOf(cookies.Browser) {
	case familyFirefox:
		return p.resolveFirefox(cookies)
	case familyChromium:
		return p.resolveChromium(cookies)
	case familySafari:
		return cookies.Spec(), nil
	default:
		return cookies.Spec(), nil
	}
}

// resolveFirefox resolves a browser of the Firefox family through its profiles.ini.
//
// Parameters:
//   - cookies: the browser and profile.
//
// Returns:
//   - string: the option's value.
//   - error: [ErrNoProfile] or [ErrBadProfile].
func (p *places) resolveFirefox(cookies Cookies) (string, error) {
	fork := cookies.Browser != browserFirefox
	if !fork && (cookies.Profile == "" || isPathProfile(cookies.Profile)) {
		return cookies.Spec(), nil
	}

	for _, at := range p.roots(cookies.Browser) {
		profiles := readProfiles(at.dir)
		if len(profiles) == 0 {
			continue
		}

		if cookies.Profile == "" {
			return p.withFolder(cookies.Browser, browserFirefox, profiles[0].dir)
		}

		if dir, ok := matchProfile(profiles, cookies.Profile); ok {
			return p.withFolder(cookies.Browser, browserFirefox, dir)
		}
	}

	if !fork {
		return cookies.Spec(), nil
	}

	return "", noProfile(cookies)
}

// resolveChromium resolves a Chromium browser, which yt-dlp finds by name unless only a
// flatpak or a snap keeps it.
//
// Parameters:
//   - cookies: the browser and profile.
//
// Returns:
//   - string: the option's value.
//   - error: [ErrBadProfile].
func (p *places) resolveChromium(cookies Cookies) (string, error) {
	if isPathProfile(cookies.Profile) {
		return cookies.Spec(), nil
	}

	for _, at := range p.roots(cookies.Browser) {
		dir := at.dir
		if cookies.Profile != "" {
			dir = filepath.Join(dir, cookies.Profile)
		}

		if !isDir(dir) {
			continue
		}

		if at.byName {
			return cookies.Spec(), nil
		}

		return p.withFolder(cookies.Browser, cookies.Browser, dir)
	}

	return cookies.Spec(), nil
}

// withFolder writes the option for a profile's folder, refusing one yt-dlp would misread: a
// :: mark, which starts a Firefox container, a dollar sign, or a percent sign on Windows, which
// yt-dlp expands as a variable, or a control character.
//
// Parameters:
//   - browser: the browser, which the error names.
//   - as: the browser yt-dlp reads the folder as, such as firefox for a fork.
//   - dir: the folder.
//
// Returns:
//   - string: such as firefox:/home/me/.zen/abcd.Default.
//   - error: [ErrBadProfile].
func (p *places) withFolder(browser, as, dir string) (string, error) {
	bad := strings.Contains(dir, containerMark) || strings.Contains(dir, "$") ||
		(p.goos == systemWindows && strings.Contains(dir, "%")) || strings.ContainsFunc(dir, unicode.IsControl)
	if bad {
		return "", fmt.Errorf("%w: the folder of the %s profile holds characters yt-dlp misreads", ErrBadProfile,
			BrowserTitle(browser))
	}

	return as + ":" + dir, nil
}

// matchProfile finds a profile by its name in profiles.ini, then in any case, then by its
// folder's name, as yt-dlp names a Firefox profile.
//
// Parameters:
//   - profiles: the profiles.
//   - name: the name.
//
// Returns:
//   - string: the profile's folder.
//   - bool: whether a profile matched.
func matchProfile(profiles []firefoxProfile, name string) (string, bool) {
	for _, match := range []func(p firefoxProfile) bool{
		func(p firefoxProfile) bool { return p.name == name },
		func(p firefoxProfile) bool { return strings.EqualFold(p.name, name) },
		func(p firefoxProfile) bool { return filepath.Base(p.dir) == name },
	} {
		if i := slices.IndexFunc(profiles, match); i >= 0 {
			return profiles[i].dir, true
		}
	}

	return "", false
}

// isPathProfile reports whether a profile is a path rather than a name, as yt-dlp tells them
// apart: by a path separator.
//
// Parameters:
//   - profile: the profile.
//
// Returns:
//   - bool: whether it holds a slash or a backslash.
func isPathProfile(profile string) bool {
	return strings.ContainsAny(profile, `/\`)
}

// noProfile says that gofi found no profile of a fork, naming the browser and the profile.
//
// Parameters:
//   - cookies: the browser and profile.
//
// Returns:
//   - error: [ErrNoProfile].
func noProfile(cookies Cookies) error {
	if cookies.Profile == "" {
		return fmt.Errorf("%w: %s keeps no profile on this computer", ErrNoProfile, BrowserTitle(cookies.Browser))
	}

	return fmt.Errorf("%w: %s has no profile named %q", ErrNoProfile, BrowserTitle(cookies.Browser),
		scrubControls(cookies.Profile))
}
