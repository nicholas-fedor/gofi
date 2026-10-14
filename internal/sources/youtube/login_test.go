// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package youtube

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/internal/accounts"
)

// TestNewCookies covers the browsers and profiles yt-dlp reads cookies from: every browser it
// supports, in any case, and a profile kept as given, while a browser it does not support, and a
// profile that would read as an option, hold a control character or pick a Firefox container,
// are refused.
func TestNewCookies(t *testing.T) {
	t.Parallel()

	for _, browser := range Browsers() {
		cookies, err := NewCookies(" "+BrowserTitle(browser)+" ", "")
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
		{name: "unknown browser", browser: "netscape", want: ErrBadBrowser},
		{name: "keyring", browser: "chrome+kwallet", want: ErrBadBrowser},
		{name: "empty browser", browser: "", want: ErrBadBrowser},
		{name: "dash", browser: "firefox", profile: "--exec=rm", want: ErrBadProfile},
		{name: "newline", browser: "firefox", profile: "work\n--exec", want: ErrBadProfile},
		{name: "escape", browser: "firefox", profile: "work\x1b[31m", want: ErrBadProfile},
		{name: "container", browser: "firefox", profile: "work::Personal", want: ErrBadProfile},
		{name: "fork", browser: "LibreWolf", profile: " Work ", spec: "librewolf:Work"},
		{name: "fork path", browser: "zen", profile: "/home/me/.zen/x", want: ErrForkProfilePath},
		{name: "fork windows path", browser: "floorp", profile: `C:\\x`, want: ErrForkProfilePath},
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

// TestParseCookies covers the option as the command line takes it: the browser, then the
// profile after the first colon only.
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
	require.ErrorIs(t, err, ErrBadBrowser)
}

// TestLoginOf covers reading each mode back from what an account records, its summary and its
// details, and an account that records what gofi does not know.
func TestLoginOf(t *testing.T) {
	t.Parallel()

	// cases lists each account's details and user, the mode they read as, and its summary.
	cases := []struct {
		name    string
		extra   map[string]string
		user    string
		mode    Mode
		summary string
	}{
		{name: "none", extra: map[string]string{}, mode: ModeNone, summary: "no account"},
		{name: "nil details", extra: nil, mode: ModeNone, summary: "no account"},
		{
			name: "cookies", extra: map[string]string{"mode": "cookies", "browser": "firefox"}, mode: ModeCookies,
			summary: "cookies from Firefox",
		},
		{
			name: "cookies with a profile", mode: ModeCookies, summary: "cookies from Chrome (Profile 1)",
			extra: map[string]string{"mode": "cookies", "browser": "chrome", "profile": "Profile 1"},
		},
		{
			name: "google", extra: map[string]string{"mode": "google"}, user: "nick", mode: ModeGoogle,
			summary: "Google account · nick",
		},
		{
			name: "google without a channel", extra: map[string]string{"mode": "google"}, mode: ModeGoogle,
			summary: "Google account",
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			acct := accounts.Account{Kind: accounts.KindYouTube, Name: "yt", User: tc.user, Extra: tc.extra}

			login, err := LoginOf(&acct)
			require.NoError(t, err)
			assert.Equal(t, tc.mode, login.Mode)
			assert.Equal(t, tc.summary, login.Summary())

			if len(tc.extra) > 0 {
				assert.Equal(t, tc.extra, login.extra(), "the details round-trip")
			}
		})
	}

	unknown := accounts.Account{Kind: accounts.KindYouTube, Name: "yt", Extra: map[string]string{"mode": "oauth"}}

	_, err := LoginOf(&unknown)
	require.ErrorIs(t, err, ErrBadLogin)

	tampered := accounts.Account{
		Kind: accounts.KindYouTube, Name: "yt", Extra: map[string]string{"mode": "cookies", "browser": "lynx"},
	}

	_, err = LoginOf(&tampered)
	require.ErrorIs(t, err, ErrBadBrowser)

	assert.Empty(t, (&Login{Mode: 0}).Summary())
	assert.Empty(t, (&Login{Mode: 0}).extra())
	assert.Empty(t, BrowserTitle(""))
}
