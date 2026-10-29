// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package browsers

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/internal/dirs/dirstest"
)

// TestMain runs the tests away from the real home directory, which System resolves.
func TestMain(m *testing.M) {
	os.Exit(dirstest.RunIsolated(m))
}

// TestBrowserLists covers the browsers yt-dlp knows by name and the forks gofi finds itself. It
// also covers the copy's names for them.
func TestBrowserLists(t *testing.T) {
	t.Parallel()

	assert.Equal(t, []string{"brave", "chrome", "chromium", "edge", "firefox", "opera", "safari", "vivaldi", "whale"},
		Names())
	assert.Equal(t, []string{"floorp", "librewolf", "waterfox", "zen"}, Forks())

	list := Forks()
	list[0] = "changed"
	assert.Equal(t, "floorp", Forks()[0], "the list is a copy")

	for browser, title := range map[string]string{
		"firefox": "Firefox", "librewolf": "LibreWolf", "zen": "Zen", "floorp": "Floorp", "waterfox": "Waterfox",
		"": "",
	} {
		assert.Equal(t, title, Title(browser), browser)
	}
}

// TestFoundBrowsers covers detection on a Linux computer. The browsers with a profile come first,
// with their profile names and the default first. The rest follow. Each group is in the order of
// Names then Forks. Every name it reports resolves to a folder that holds a cookie database.
func TestFoundBrowsers(t *testing.T) {
	t.Parallel()

	where := testPlaces(t, "linux")

	firefoxRoot(t, filepath.Join(where.home, ".zen"))
	firefoxRoot(t, filepath.Join(where.home, ".var/app/io.gitlab.librewolf-community/config/librewolf/librewolf"))
	firefoxRoot(t, filepath.Join(where.home, "snap/firefox/common/.mozilla/firefox"))
	chromiumRoot(t, filepath.Join(where.home, ".var/app/com.brave.Browser/config/BraveSoftware/Brave-Browser"))
	chromiumRoot(t, filepath.Join(where.config, "google-chrome"))
	require.NoError(t, os.MkdirAll(filepath.Join(where.config, "opera"), 0o700))
	require.NoError(t, os.MkdirAll(filepath.Join(where.config, "vivaldi"), 0o700), "a folder with no profile")

	found, err := listBrowsers(t.Context(), &where)
	require.NoError(t, err)

	profiles := []string{"default-release", "Work"}
	chromium := []string{"Default", "Profile 1"}

	assert.Equal(t, []Found{
		{Browser: "brave", Profiles: chromium, Found: true},
		{Browser: "chrome", Profiles: chromium, Found: true},
		{Browser: "firefox", Profiles: profiles, Found: true},
		{Browser: "opera", Profiles: nil, Found: true},
		{Browser: "librewolf", Profiles: profiles, Found: true},
		{Browser: "zen", Profiles: profiles, Found: true},
		{Browser: "chromium", Profiles: nil, Found: false},
		{Browser: "edge", Profiles: nil, Found: false},
		{Browser: "safari", Profiles: nil, Found: false},
		{Browser: "vivaldi", Profiles: nil, Found: false},
		{Browser: "whale", Profiles: nil, Found: false},
		{Browser: "floorp", Profiles: nil, Found: false},
		{Browser: "waterfox", Profiles: nil, Found: false},
	}, found)

	for _, browser := range found {
		for _, profile := range browser.Profiles {
			cookies, err := NewCookies(browser.Browser, profile)
			require.NoError(t, err, browser.Browser, profile)

			spec, err := where.Resolve(cookies)
			require.NoError(t, err)

			if browser.Browser == browserChrome {
				assert.Equal(t, cookies.Spec(), spec, "yt-dlp finds the native Chrome by name")

				continue
			}

			_, dir, ok := strings.Cut(spec, ":")
			require.True(t, ok, spec)
			assert.True(t, isFile(filepath.Join(dir, "cookies.sqlite")) || isFile(filepath.Join(dir, "Network", "Cookies")),
				"%s:%s resolves to a cookie database", browser.Browser, profile)
		}
	}
}

// TestFoundBrowsersElsewhere covers Safari, which counts on macOS alone, and a fork under
// %APPDATA% on Windows.
func TestFoundBrowsersElsewhere(t *testing.T) {
	t.Parallel()

	mac := testPlaces(t, systemMac)
	writeFile(t, filepath.Join(mac.home, "Library/Containers/com.apple.Safari/Data/Library/Cookies/Cookies.binarycookies"),
		"")

	found, err := listBrowsers(t.Context(), &mac)
	require.NoError(t, err)
	assert.Equal(t, Found{Browser: "safari", Profiles: nil, Found: true}, found[0])

	linux := mac
	linux.goos = "linux"

	found, err = listBrowsers(t.Context(), &linux)
	require.NoError(t, err)
	assert.False(t, found[0].Found, "Safari counts on macOS alone")

	windows := testPlaces(t, systemWindows)
	profilesFolderRoot(t, filepath.Join(windows.appData, "Waterfox"))

	found, err = listBrowsers(t.Context(), &windows)
	require.NoError(t, err)
	assert.Equal(t, Found{Browser: "waterfox", Profiles: []string{"default"}, Found: true}, found[0])
}

// TestFoundBrowsersCanceled covers a search whose context ended.
func TestFoundBrowsersCanceled(t *testing.T) {
	t.Parallel()

	ctx, cancel := context.WithCancel(t.Context())
	cancel()

	_, err := Find(ctx)
	require.ErrorIs(t, err, context.Canceled)

	found, err := Find(t.Context())
	require.NoError(t, err)
	assert.Len(t, found, len(Names())+len(Forks()), "the isolated home keeps no browser")
}
