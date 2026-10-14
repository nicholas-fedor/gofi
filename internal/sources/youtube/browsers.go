// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package youtube

import (
	"context"
	"fmt"
	"slices"
	"strings"
)

// FoundBrowser is a browser gofi reads YouTube cookies from, and its profiles on this computer.
type FoundBrowser struct {
	// Browser is the browser by the name gofi records, such as firefox or zen.
	Browser string
	// Profiles are the names of its profiles, which [NewCookies] takes, with the one the browser
	// opens by default first. Opera and Safari keep no named profiles.
	Profiles []string
	// Found reports whether the browser keeps a profile on this computer.
	Found bool
}

// family is how a browser keeps its profiles, which decides how yt-dlp reads them.
type family int

// The browser families.
const (
	// familyChromium keeps a user data folder with one folder per profile, which yt-dlp names
	// by the profile's folder, such as Profile 1.
	familyChromium family = iota + 1
	// familyFirefox keeps a profiles.ini that names its profiles' folders.
	familyFirefox
	// familySafari keeps one cookie file and no profiles.
	familySafari
)

// The browsers yt-dlp reads cookies from by name, as its --cookies-from-browser option names
// them.
const (
	// browserBrave is Brave.
	browserBrave = "brave"
	// browserChrome is Google Chrome.
	browserChrome = "chrome"
	// browserChromium is Chromium.
	browserChromium = "chromium"
	// browserEdge is Microsoft Edge.
	browserEdge = "edge"
	// browserFirefox is Firefox, whose profiles the Firefox forks share the shape of.
	browserFirefox = "firefox"
	// browserOpera is Opera.
	browserOpera = "opera"
	// browserSafari is Safari.
	browserSafari = "safari"
	// browserVivaldi is Vivaldi.
	browserVivaldi = "vivaldi"
	// browserWhale is Naver Whale.
	browserWhale = "whale"
)

// The Firefox forks, which yt-dlp does not know by name. gofi finds their profiles itself and
// passes yt-dlp the profile's folder as a Firefox profile.
const (
	// browserFloorp is Floorp.
	browserFloorp = "floorp"
	// browserLibreWolf is LibreWolf.
	browserLibreWolf = "librewolf"
	// browserWaterfox is Waterfox.
	browserWaterfox = "waterfox"
	// browserZen is Zen.
	browserZen = "zen"
)

var (
	// browsers lists the browsers yt-dlp reads cookies from by name, as its
	// --cookies-from-browser option names them.
	browsers = []string{
		browserBrave, browserChrome, browserChromium, browserEdge, browserFirefox, browserOpera, browserSafari,
		browserVivaldi, browserWhale,
	}
	// forks lists the Firefox forks gofi reads cookies from through their profiles' folders.
	forks = []string{browserFloorp, browserLibreWolf, browserWaterfox, browserZen}
	// titles names the browsers whose names the copy does not write by capitalizing the first
	// letter alone.
	titles = map[string]string{browserLibreWolf: "LibreWolf"}
)

// Browsers returns the browsers yt-dlp reads cookies from by name, for a choice of them.
//
// Returns:
//   - []string: the browsers by the names yt-dlp knows them, such as firefox, in a new slice.
func Browsers() []string {
	return slices.Clone(browsers)
}

// Forks returns the Firefox forks gofi reads cookies from, which yt-dlp does not know by name:
// Floorp, LibreWolf, Waterfox and Zen.
//
// Returns:
//   - []string: the forks by the names gofi records, such as zen, in a new slice.
func Forks() []string {
	return slices.Clone(forks)
}

// FoundBrowsers lists every browser gofi reads cookies from: the ones that keep a profile on
// this computer first, then the rest, each in the order of [Browsers] then [Forks]. It reads
// only the local disk: each browser's profiles.ini or Local State, and whether its folders
// exist. It reads no cookies and runs nothing, so it is quick, though callers in the TUI still
// run it outside the update loop.
//
// Parameters:
//   - ctx: stops the search between browsers.
//
// Returns:
//   - []FoundBrowser: the browsers with their profiles.
//   - error: the cause of ctx when it ended.
func FoundBrowsers(ctx context.Context) ([]FoundBrowser, error) {
	where := systemPlaces()

	return listBrowsers(ctx, &where)
}

// BrowserTitle names a browser as the copy does.
//
// Parameters:
//   - browser: the browser, such as firefox.
//
// Returns:
//   - string: such as Firefox or LibreWolf.
func BrowserTitle(browser string) string {
	if title, ok := titles[browser]; ok {
		return title
	}

	if browser == "" {
		return ""
	}

	return strings.ToUpper(browser[:1]) + browser[1:]
}

// listBrowsers lists every browser with its profiles under where.
//
// Parameters:
//   - ctx: stops the search between browsers.
//   - where: the folders the browsers keep their profiles under.
//
// Returns:
//   - []FoundBrowser: the browsers found first, then the rest.
//   - error: the cause of ctx when it ended.
func listBrowsers(ctx context.Context, where *places) ([]FoundBrowser, error) {
	all := slices.Concat(browsers, forks)
	found := make([]FoundBrowser, 0, len(all))
	missing := make([]FoundBrowser, 0, len(all))

	for _, browser := range all {
		if ctx.Err() != nil {
			return nil, fmt.Errorf("find browsers: %w", context.Cause(ctx))
		}

		profiles, ok := where.profiles(browser)
		if !ok {
			missing = append(missing, FoundBrowser{Browser: browser, Profiles: nil, Found: false})

			continue
		}

		found = append(found, FoundBrowser{Browser: browser, Profiles: profiles, Found: true})
	}

	return append(found, missing...), nil
}

// familyOf returns how a browser keeps its profiles.
//
// Parameters:
//   - browser: the browser.
//
// Returns:
//   - family: its family.
func familyOf(browser string) family {
	switch {
	case browser == browserSafari:
		return familySafari
	case browser == browserFirefox, slices.Contains(forks, browser):
		return familyFirefox
	default:
		return familyChromium
	}
}
