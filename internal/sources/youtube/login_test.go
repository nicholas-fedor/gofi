// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package youtube

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/internal/sources/accounts"
	"github.com/nicholas-fedor/gofi/internal/sources/youtube/browsers"
)

// TestLoginOf covers reading every way back from what an account records, its summary and its
// details: the single ways as accounts have always recorded them, which read unchanged, and
// cookies and a Google account together, in either order.
func TestLoginOf(t *testing.T) {
	t.Parallel()

	// cases lists each account's details and user, the ways they read as, and its summary.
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
		{
			name: "both", extra: map[string]string{"mode": "cookies+google", "browser": "brave"}, user: "nick",
			mode: ModeBoth, summary: "cookies from Brave · Google account · nick",
		},
		{
			name: "both with a profile", mode: ModeBoth, summary: "cookies from Brave (Work) · Google account",
			extra: map[string]string{"mode": "cookies+google", "browser": "brave", "profile": "Work"},
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			acct := accounts.Account{Kind: accounts.KindYouTube, Name: "yt", User: tc.user, Extra: tc.extra}

			login, err := LoginOf(&acct)
			require.NoError(t, err)
			assert.Equal(t, tc.mode, login.Mode())
			assert.Equal(t, tc.summary, login.Summary())
			assert.Equal(t, tc.mode == ModeGoogle || tc.mode == ModeBoth, login.Google)
			assert.Equal(t, tc.mode == ModeCookies || tc.mode == ModeBoth, login.Cookies != nil)

			if len(tc.extra) > 0 {
				assert.Equal(t, tc.extra, login.extra(), "the details round-trip")
			}
		})
	}

	reversed := accounts.Account{
		Kind: accounts.KindYouTube, Name: "yt", User: "nick",
		Extra: map[string]string{"mode": "google+cookies", "browser": "zen"},
	}

	login, err := LoginOf(&reversed)
	require.NoError(t, err)
	assert.Equal(t, ModeBoth, login.Mode())
	assert.Equal(t, "cookies+google", login.extra()["mode"], "the ways are written in one order")
}

// TestLoginOfRefuses covers an account that records what gofi does not know: an unknown way, one
// way twice, an empty way, and a browser gofi does not read.
func TestLoginOfRefuses(t *testing.T) {
	t.Parallel()

	for _, mode := range []string{"oauth", "cookies+cookies", "google+", "+", "cookies+oauth"} {
		acct := accounts.Account{
			Kind: accounts.KindYouTube, Name: "yt", Extra: map[string]string{"mode": mode, "browser": "firefox"},
		}

		_, err := LoginOf(&acct)
		require.ErrorIs(t, err, ErrBadLogin, mode)
	}

	for _, mode := range []string{"cookies", "cookies+google"} {
		tampered := accounts.Account{
			Kind: accounts.KindYouTube, Name: "yt", Extra: map[string]string{"mode": mode, "browser": "lynx"},
		}

		_, err := LoginOf(&tampered)
		require.ErrorIs(t, err, browsers.ErrUnknown, mode)
	}

	assert.Equal(t, "no account", Login{}.Summary())
	assert.Empty(t, Login{}.extra())
	assert.Empty(t, browsers.Title(""))
}

// TestCloneCookies covers a sign-in keeping its own copy of a browser and profile, and nil
// staying nil.
func TestCloneCookies(t *testing.T) {
	t.Parallel()

	original := &browsers.Cookies{Browser: "brave", Profile: ""}
	kept := cloneCookies(original)
	original.Browser = "zen"

	assert.Equal(t, "brave", kept.Browser)
	assert.Nil(t, cloneCookies(nil))
}
