// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package browsers

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
)

// TestRoots covers the folders gofi looks in for each family on each system:
//   - a fork's legacy folder before its XDG one and its flatpak's.
//   - Firefox in yt-dlp's order.
//   - a Chromium browser's native folder, which yt-dlp finds by name, before its flatpak and
//     snap on Linux alone.
//   - Opera under the roaming application data on Windows.
func TestRoots(t *testing.T) {
	t.Parallel()

	where := Places{
		goos: "linux", home: "/h", config: "/h/.config", appData: `C:\Roaming`, localAppData: `C:\Local`,
	}
	mac, windows := where, where
	mac.goos, windows.goos = systemMac, systemWindows

	for _, tc := range []struct {
		name    string
		where   Places
		browser string
		want    []root
	}{
		{name: "zen on linux", where: where, browser: browserZen, want: []root{
			{dir: "/h/.zen", byName: false},
			{dir: "/h/.config/zen", byName: false},
			{dir: "/h/.var/app/app.zen_browser.zen/.zen", byName: false},
			{dir: "/h/.var/app/app.zen_browser.zen/config/zen", byName: false},
		}},
		{name: "librewolf on linux", where: where, browser: browserLibreWolf, want: []root{
			{dir: "/h/.librewolf", byName: false},
			{dir: "/h/.config/librewolf/librewolf", byName: false},
			{dir: "/h/.var/app/io.gitlab.librewolf-community/.librewolf", byName: false},
			{dir: "/h/.var/app/io.gitlab.librewolf-community/config/librewolf/librewolf", byName: false},
		}},
		{name: "waterfox on linux", where: where, browser: browserWaterfox, want: []root{
			{dir: "/h/.waterfox", byName: false}, {dir: "/h/.var/app/net.waterfox.waterfox/.waterfox", byName: false},
		}},
		{name: "firefox on linux", where: where, browser: browserFirefox, want: []root{
			{dir: "/h/.config/mozilla/firefox", byName: false},
			{dir: "/h/.mozilla/firefox", byName: false},
			{dir: "/h/.var/app/org.mozilla.firefox/config/mozilla/firefox", byName: false},
			{dir: "/h/.var/app/org.mozilla.firefox/.mozilla/firefox", byName: false},
			{dir: "/h/snap/firefox/common/.mozilla/firefox", byName: false},
		}},
		{name: "brave on linux", where: where, browser: browserBrave, want: []root{
			{dir: "/h/.config/BraveSoftware/Brave-Browser", byName: true},
			{dir: "/h/.var/app/com.brave.Browser/config/BraveSoftware/Brave-Browser", byName: false},
			{dir: "/h/snap/brave/current/.config/BraveSoftware/Brave-Browser", byName: false},
		}},
		{name: "edge on linux", where: where, browser: browserEdge, want: []root{
			{dir: "/h/.config/microsoft-edge", byName: true},
		}},
		{name: "floorp on macOS", where: mac, browser: browserFloorp, want: []root{
			{dir: "/h/Library/Application Support/Floorp", byName: false},
		}},
		{name: "brave on macOS", where: mac, browser: browserBrave, want: []root{
			{dir: "/h/Library/Application Support/BraveSoftware/Brave-Browser", byName: true},
		}},
		{name: "zen on windows", where: windows, browser: browserZen, want: []root{
			{dir: joinFolder(`C:\Roaming`, "zen"), byName: false},
		}},
		{name: "firefox on windows", where: windows, browser: browserFirefox, want: []root{
			{dir: joinFolder(`C:\Roaming`, `Mozilla\Firefox`), byName: false},
			{
				dir:    joinFolder(`C:\Local`, `Packages\Mozilla.Firefox_n80bbvh6b1yt2\LocalCache\Roaming\Mozilla\Firefox`),
				byName: false,
			},
		}},
		{name: "opera on windows", where: windows, browser: browserOpera, want: []root{
			{dir: joinFolder(`C:\Roaming`, `Opera Software\Opera Stable`), byName: true},
		}},
		{name: "safari", where: mac, browser: browserSafari, want: nil},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			want := make([]root, 0, len(tc.want))
			for _, r := range tc.want {
				want = append(want, root{dir: filepath.FromSlash(r.dir), byName: r.byName})
			}

			got := tc.where.roots(tc.browser)
			if len(tc.want) == 0 {
				assert.Empty(t, got)

				return
			}

			assert.Equal(t, want, got)
		})
	}
}

// TestRootsWithoutBases covers a computer with neither a home folder nor application data set,
// whose folders are left out rather than made relative.
func TestRootsWithoutBases(t *testing.T) {
	t.Parallel()

	assert.Empty(t, (&Places{goos: "linux"}).roots(browserZen))
	assert.Empty(t, (&Places{goos: systemWindows}).roots(browserChrome))
	assert.Empty(t, (&Places{goos: systemMac}).roots(browserFirefox))
}

// TestSystemPlaces covers the computer's own folders following the isolated home TestMain sets.
func TestSystemPlaces(t *testing.T) {
	t.Parallel()

	where := System()
	assert.NotEmpty(t, where.goos)
	assert.Equal(t, os.Getenv("HOME"), where.home)
}
