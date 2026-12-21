// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package browsers

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// TestNewCookies covers the browsers and profiles yt-dlp reads cookies from. It takes every browser
// yt-dlp supports, in any case, and keeps a profile as given.
//
// A browser it does not support is refused, and so is a profile that would read as an option, hold
// a control character, or pick a Firefox container.
func TestNewCookies(t *testing.T) {
	t.Parallel()

	for _, browser := range Names() {
		cookies, err := NewCookies(" "+Title(browser)+" ", "")
		require.NoError(t, err, browser)
		assert.Equal(t, Cookies{Browser: browser, Profile: ""}, cookies)
		assert.Equal(t, browser, cookies.Spec())
	}

	// cases lists each browser and profile, and the error they give.
	cases := []struct {
		name    string
		browser string
		profile string
		want    error
		spec    string
	}{
		{name: "profile", browser: "chrome", profile: " Profile 1 ", spec: "chrome:Profile 1"},
		{name: "windows path", browser: "firefox", profile: `C:\Users\me\Firefox`, spec: `firefox:C:\Users\me\Firefox`},
		{name: "unknown browser", browser: "netscape", want: ErrUnknown},
		{name: "keyring", browser: "chrome+kwallet", want: ErrUnknown},
		{name: "empty browser", browser: "", want: ErrUnknown},
		{name: "dash", browser: "firefox", profile: "--exec=rm", want: ErrBadProfile},
		{name: "newline", browser: "firefox", profile: "work\n--exec", want: ErrBadProfile},
		{name: "escape", browser: "firefox", profile: "work\x1b[31m", want: ErrBadProfile},
		{name: "container", browser: "firefox", profile: "work::Personal", want: ErrBadProfile},
		{name: "fork", browser: "LibreWolf", profile: " Work ", spec: "librewolf:Work"},
		{name: "fork path", browser: "zen", profile: "/home/me/.zen/x", want: errForkProfilePath},
		{name: "fork windows path", browser: "floorp", profile: `C:\\x`, want: errForkProfilePath},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			cookies, err := NewCookies(tc.browser, tc.profile)
			if tc.want != nil {
				require.ErrorIs(t, err, tc.want)

				return
			}

			require.NoError(t, err)
			assert.Equal(t, tc.spec, cookies.Spec())
		})
	}
}

// TestParseCookies covers the option as the command line takes it, with the browser before the
// first colon and the profile after it.
func TestParseCookies(t *testing.T) {
	t.Parallel()

	cookies, err := ParseCookies("Firefox")
	require.NoError(t, err)
	assert.Equal(t, Cookies{Browser: "firefox", Profile: ""}, cookies)

	cookies, err = ParseCookies(`edge:D:\profiles\work`)
	require.NoError(t, err)
	assert.Equal(t, Cookies{Browser: "edge", Profile: `D:\profiles\work`}, cookies)

	_, err = ParseCookies("firefox:-v")
	require.ErrorIs(t, err, ErrBadProfile)

	_, err = ParseCookies(":default")
	require.ErrorIs(t, err, ErrUnknown)
}

// TestCookiesSummary covers the browser and profile as a sign-in's summary shows them, and a
// copy that a sign-in keeps as its own.
func TestCookiesSummary(t *testing.T) {
	t.Parallel()

	assert.Equal(t, "cookies from Firefox", Cookies{Browser: "firefox", Profile: ""}.Summary())
	assert.Equal(t, "cookies from Chrome (Profile 1)", Cookies{Browser: "chrome", Profile: "Profile 1"}.Summary())
}

// TestClone covers the copy of a browser and profile, which a change to the original leaves alone,
// and the copy of nil, which is nil, and the copy of nil is nil.
func TestClone(t *testing.T) {
	t.Parallel()

	original := &Cookies{Browser: "brave", Profile: ""}
	kept := Clone(original)
	original.Browser = "zen"

	assert.Equal(t, "brave", kept.Browser)
	assert.Nil(t, Clone(nil))
}
