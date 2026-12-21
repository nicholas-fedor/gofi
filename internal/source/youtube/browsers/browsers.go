// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package browsers

import (
	"context"
	"fmt"
	"slices"
	"strings"
)

// Found is a browser gofi reads YouTube cookies from, and its profiles on this computer.
type Found struct {
	// Browser is the browser by the name gofi records, such as "firefox" or "zen".
	Browser string
	// Profiles are the names of its profiles, which [NewCookies] takes, with the one the browser
	// opens by default first, or none for Opera and Safari.
	Profiles []string
	// Found reports whether the browser keeps a profile on this computer.
	Found bool
}

// family is how a browser keeps its profiles, which decides how yt-dlp reads them.
type family int

// The browser families.
const (
	// familyChromium keeps a user data folder with one folder per profile. yt-dlp names a profile
	// by its folder, such as Profile 1.
	familyChromium family = iota + 1
	// familyFirefox keeps a profiles.ini that lists its profiles' folders.
	familyFirefox
	// familySafari keeps one cookie file and no profiles.
	familySafari
)

// The browsers yt-dlp reads cookies from by name.
const (
	// browserBrave is yt-dlp's name for Brave.
	browserBrave = "brave"
	// browserChrome is Google Chrome.
	browserChrome = "chrome"
	// browserChromium is yt-dlp's name for Chromium.
	browserChromium = "chromium"
	// browserEdge is Microsoft Edge.
	browserEdge = "edge"
	// browserFirefox is Firefox, whose forks keep their profiles the same way.
	browserFirefox = "firefox"
	// browserOpera is yt-dlp's name for Opera.
	browserOpera = "opera"
	// browserSafari is yt-dlp's name for Safari.
	browserSafari = "safari"
	// browserVivaldi is yt-dlp's name for Vivaldi.
	browserVivaldi = "vivaldi"
	// browserWhale is Naver Whale.
	browserWhale = "whale"
)

// The Firefox forks, which yt-dlp does not know by name. gofi finds their profiles itself and
// passes yt-dlp the profile's folder as a Firefox profile.
const (
	// browserFloorp is gofi's name for Floorp.
	browserFloorp = "floorp"
	// browserLibreWolf is LibreWolf.
	browserLibreWolf = "librewolf"
	// browserWaterfox is gofi's name for Waterfox.
	browserWaterfox = "waterfox"
	// browserZen is gofi's name for Zen.
	browserZen = "zen"
)

var (
	// browsers lists the browsers yt-dlp reads cookies from by name.
	browsers = []string{
		browserBrave, browserChrome, browserChromium, browserEdge, browserFirefox, browserOpera, browserSafari,
		browserVivaldi, browserWhale,
	}
	// forks lists the Firefox forks gofi reads cookies from through their profiles' folders.
	forks = []string{browserFloorp, browserLibreWolf, browserWaterfox, browserZen}
	// titles maps a browser to its name in the copy, for the browsers whose names need more than a
	// capital first letter.
	titles = map[string]string{browserLibreWolf: "LibreWolf"}
)

// Names returns the browsers yt-dlp reads cookies from by name, for a choice of them.
//
// Returns:
//   - []string: the browsers by the names yt-dlp knows them, such as "firefox", in a new slice.
func Names() []string {
	return slices.Clone(browsers)
}

// Forks returns the Firefox forks gofi reads cookies from, which yt-dlp does not know by name.
//
// Returns:
//   - []string: the forks by the names gofi records, such as zen, in a new slice.
func Forks() []string {
	return slices.Clone(forks)
}

// Find lists every browser gofi reads cookies from.
//
// The ones that keep a profile on this computer come first and then the rest. Each group is in the
// order of [Names] then [Forks].
//
// It reads only the profiles.ini or Local State of each browser on the local disk and whether the
// browser's folders exist. It reads no cookies and runs nothing, so it is quick. Callers in the TUI
// still run it outside the update loop.
//
// Parameters:
//   - ctx: stops the search between browsers.
//
// Returns:
//   - []Found: the browsers with their profiles.
//   - error: the cause of ctx when it ended.
func Find(ctx context.Context) ([]Found, error) {
	where := System()

	return listBrowsers(ctx, &where)
}

// Title names a browser as the copy does.
//
// Parameters:
//   - browser: the browser, such as "firefox".
//
// Returns:
//   - string: such as Firefox or LibreWolf.
func Title(browser string) string {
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
//   - []Found: the browsers found first and then the rest.
//   - error: the cause of ctx when it ended.
func listBrowsers(ctx context.Context, where *Places) ([]Found, error) {
	all := slices.Concat(browsers, forks)
	found := make([]Found, 0, len(all))
	missing := make([]Found, 0, len(all))

	for _, browser := range all {
		if ctx.Err() != nil {
			return nil, fmt.Errorf("find browsers: %w", context.Cause(ctx))
		}

		profiles, ok := where.profiles(browser)
		if !ok {
			missing = append(missing, Found{Browser: browser, Profiles: nil, Found: false})

			continue
		}

		found = append(found, Found{Browser: browser, Profiles: profiles, Found: true})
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
