// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package youtube

import (
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// TestBrowserSpec covers each browser's --cookies-from-browser value on a Linux computer laid out
// with Zen in its legacy folder, LibreWolf in its XDG folder, Floorp as a flatpak, Firefox,
// Brave and Chromium only as a flatpak and a snap, and Chrome native: a fork becomes firefox
// with its profile's folder, Firefox does when profiles.ini names the profile, a sandboxed
// Chromium browser becomes the browser with its folder, and the rest go to yt-dlp as they are.
// Every argument list of the run carries the value.
func TestBrowserSpec(t *testing.T) {
	t.Parallel()

	where := testPlaces(t, "linux")
	zenDefault, zenWork := firefoxRoot(t, filepath.Join(where.home, ".zen"))
	libreDefault, _ := firefoxRoot(t, filepath.Join(where.config, "librewolf", "librewolf"))
	floorpDefault, _ := firefoxRoot(t, filepath.Join(where.home, ".var/app/one.ablaze.floorp/.floorp"))
	_, firefoxWork := firefoxRoot(t, filepath.Join(where.home, ".mozilla", "firefox"))
	braveFlatpak := filepath.Join(where.home, ".var/app/com.brave.Browser/config/BraveSoftware/Brave-Browser")
	chromiumSnap := filepath.Join(where.home, "snap/chromium/common/chromium")

	chromiumRoot(t, braveFlatpak)
	chromiumRoot(t, chromiumSnap)
	chromiumRoot(t, filepath.Join(where.config, "google-chrome"))

	for _, tc := range []struct {
		name    string
		cookies Cookies
		want    string
	}{
		{name: "zen default", cookies: Cookies{Browser: browserZen, Profile: ""}, want: "firefox:" + zenDefault},
		{name: "zen by name", cookies: Cookies{Browser: browserZen, Profile: "Work"}, want: "firefox:" + zenWork},
		{name: "zen in any case", cookies: Cookies{Browser: browserZen, Profile: "work"}, want: "firefox:" + zenWork},
		{
			name: "zen by folder", cookies: Cookies{Browser: browserZen, Profile: "efgh.work"},
			want: "firefox:" + zenWork,
		},
		{
			name: "librewolf in its XDG folder", cookies: Cookies{Browser: browserLibreWolf, Profile: ""},
			want: "firefox:" + libreDefault,
		},
		{
			name: "floorp flatpak", cookies: Cookies{Browser: browserFloorp, Profile: ""},
			want: "firefox:" + floorpDefault,
		},
		{name: "firefox", cookies: Cookies{Browser: browserFirefox, Profile: ""}, want: "firefox"},
		{
			name: "firefox by name", cookies: Cookies{Browser: browserFirefox, Profile: "Work"},
			want: "firefox:" + firefoxWork,
		},
		{
			name: "firefox by a name yt-dlp finds", cookies: Cookies{Browser: browserFirefox, Profile: "old.folder"},
			want: "firefox:old.folder",
		},
		{
			name: "firefox by path", cookies: Cookies{Browser: browserFirefox, Profile: "/elsewhere/p"},
			want: "firefox:/elsewhere/p",
		},
		{name: "brave flatpak", cookies: Cookies{Browser: browserBrave, Profile: ""}, want: "brave:" + braveFlatpak},
		{
			name: "brave flatpak profile", cookies: Cookies{Browser: browserBrave, Profile: "Profile 1"},
			want: "brave:" + filepath.Join(braveFlatpak, "Profile 1"),
		},
		{
			name: "brave profile nowhere", cookies: Cookies{Browser: browserBrave, Profile: "Profile 9"},
			want: "brave:Profile 9",
		},
		{name: "chromium snap", cookies: Cookies{Browser: browserChromium, Profile: ""}, want: "chromium:" + chromiumSnap},
		{name: "chrome native", cookies: Cookies{Browser: browserChrome, Profile: "Profile 1"}, want: "chrome:Profile 1"},
		{name: "edge", cookies: Cookies{Browser: browserEdge, Profile: "Profile 1"}, want: "edge:Profile 1"},
		{name: "vivaldi", cookies: Cookies{Browser: browserVivaldi, Profile: ""}, want: "vivaldi"},
		{name: "safari", cookies: Cookies{Browser: browserSafari, Profile: ""}, want: "safari"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			got, err := where.resolve(tc.cookies)
			require.NoError(t, err)
			assert.Equal(t, tc.want, got)

			src := &Source{login: Login{Cookies: tc.cookies, Channel: "", Mode: ModeCookies}, where: where}

			args, err := src.args()
			require.NoError(t, err)

			for _, run := range argCases(args) {
				assertCookies(t, run.args, tc.want)
			}
		})
	}
}

// TestBrowserSpecFails covers a fork with no such profile, a fork with no profile at all, and a
// profile whose folder yt-dlp would misread, each naming the browser and never the folder.
func TestBrowserSpecFails(t *testing.T) {
	t.Parallel()

	where := testPlaces(t, "linux")
	odd := filepath.Join(where.home, ".waterfox")

	writeFile(t, filepath.Join(odd, profilesINI), "[Profile0]\nName=Odd\nPath=odd::folder\n")
	writeFile(t, filepath.Join(odd, "odd::folder", "cookies.sqlite"), "")
	firefoxRoot(t, filepath.Join(where.home, ".zen"))

	for _, tc := range []struct {
		name    string
		cookies Cookies
		want    error
		says    string
	}{
		{
			name: "no such profile", cookies: Cookies{Browser: browserZen, Profile: "Gaming"}, want: ErrNoProfile,
			says: `Zen has no profile named "Gaming"`,
		},
		{
			name: "no profile at all", cookies: Cookies{Browser: browserLibreWolf, Profile: ""}, want: ErrNoProfile,
			says: "LibreWolf keeps no profile on this computer",
		},
		{
			name: "misread folder", cookies: Cookies{Browser: browserWaterfox, Profile: ""}, want: ErrBadProfile,
			says: "the folder of the Waterfox profile",
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			_, err := where.resolve(tc.cookies)
			require.ErrorIs(t, err, tc.want)
			assert.Contains(t, err.Error(), tc.says)
			assert.NotContains(t, err.Error(), where.home, "no error names a folder")

			src := &Source{login: Login{Cookies: tc.cookies, Channel: "", Mode: ModeCookies}, where: where}

			_, err = src.args()
			require.ErrorIs(t, err, tc.want)
		})
	}
}

// TestBrowserSpecElsewhere covers the macOS and Windows layouts, where a fork's profiles live in
// its Profiles folder, and a Windows folder with a percent sign, which yt-dlp would expand.
func TestBrowserSpecElsewhere(t *testing.T) {
	t.Parallel()

	mac := testPlaces(t, systemMac)
	zen := profilesFolderRoot(t, filepath.Join(mac.appSupport(), "zen"))

	got, err := mac.resolve(Cookies{Browser: browserZen, Profile: "Default"})
	require.NoError(t, err)
	assert.Equal(t, "firefox:"+zen, got)

	windows := testPlaces(t, systemWindows)
	floorp := profilesFolderRoot(t, filepath.Join(windows.appData, "Floorp"))

	got, err = windows.resolve(Cookies{Browser: browserFloorp, Profile: ""})
	require.NoError(t, err)
	assert.Equal(t, "firefox:"+floorp, got)

	windows.appData = filepath.Join(windows.home, "100%", "Roaming")
	profilesFolderRoot(t, filepath.Join(windows.appData, "Floorp"))

	_, err = windows.resolve(Cookies{Browser: browserFloorp, Profile: ""})
	require.ErrorIs(t, err, ErrBadProfile)
}

// TestArgsWithoutCookies covers a source with no account, whose runs carry no cookie option.
func TestArgsWithoutCookies(t *testing.T) {
	t.Parallel()

	src := &Source{login: Login{Cookies: Cookies{Browser: "", Profile: ""}, Channel: "", Mode: ModeNone}}

	args, err := src.args()
	require.NoError(t, err)
	assert.Nil(t, args.cookies)
}
