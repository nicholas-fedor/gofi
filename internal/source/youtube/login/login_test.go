// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package login

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/internal/accounts"
	"github.com/nicholas-fedor/gofi/internal/signin"
	"github.com/nicholas-fedor/gofi/internal/source/youtube/browsers"
)

// TestLoginOf covers reading every way back from what an account records, with its summary and its
// details. A way recorded alone reads as that way. Cookies and a Google account together read in
// either order.
func TestLoginOf(t *testing.T) {
	t.Parallel()

	// cases lists each account's details and user, the ways they read as, and its summary.
	cases := []struct {
		name    string
		extra   map[string]string
		user    string
		summary string
		cookies bool
		google  bool
	}{
		{name: "none", extra: map[string]string{}, summary: "no account"},
		{name: "nil details", extra: nil, summary: "no account"},
		{
			name: "cookies", extra: map[string]string{"mode": "cookies", "browser": "firefox"}, cookies: true,
			summary: "cookies from Firefox",
		},
		{
			name: "cookies with a profile", cookies: true, summary: "cookies from Chrome (Profile 1)",
			extra: map[string]string{"mode": "cookies", "browser": "chrome", "profile": "Profile 1"},
		},
		{
			name: "google", extra: map[string]string{"mode": "google"}, user: "nick", google: true,
			summary: "Google account · nick",
		},
		{
			name: "google without a channel", extra: map[string]string{"mode": "google"}, google: true,
			summary: "Google account",
		},
		{
			name: "both", extra: map[string]string{"mode": "cookies+google", "browser": "brave"}, user: "nick",
			cookies: true, google: true, summary: "cookies from Brave · Google account · nick",
		},
		{
			name: "both with a profile", cookies: true, google: true, summary: "cookies from Brave (Work) · Google account",
			extra: map[string]string{"mode": "cookies+google", "browser": "brave", "profile": "Work"},
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			acct := accounts.Account{Kind: accounts.KindYouTube, Name: "yt", User: tc.user, Extra: tc.extra}

			login, err := Of(&acct)
			require.NoError(t, err)
			assert.Equal(t, tc.summary, login.Summary())
			assert.Equal(t, tc.google, login.Google)
			assert.Equal(t, tc.cookies, login.Cookies != nil)
			assert.Equal(t, !tc.cookies && !tc.google, login.Anonymous())

			if len(tc.extra) > 0 {
				assert.Equal(t, tc.extra, login.Extra(), "the details round-trip")
			}
		})
	}

	reversed := accounts.Account{
		Kind: accounts.KindYouTube, Name: "yt", User: "nick",
		Extra: map[string]string{"mode": "google+cookies", "browser": "zen"},
	}

	login, err := Of(&reversed)
	require.NoError(t, err)
	assert.NotNil(t, login.Cookies)
	assert.True(t, login.Google)
	assert.Equal(t, "cookies+google", login.Extra()["mode"], "the ways are written in one order")
}

// TestLoginOfRefuses covers an account that records what gofi does not know. That is an unknown
// way, one way twice, an empty way, or a browser gofi does not read. An account of another kind
// records no YouTube sign-in, even with a mode detail of its own.
func TestLoginOfRefuses(t *testing.T) {
	t.Parallel()

	for _, mode := range []string{"oauth", "cookies+cookies", "google+", "+", "cookies+oauth"} {
		acct := accounts.Account{
			Kind: accounts.KindYouTube, Name: "yt", Extra: map[string]string{"mode": mode, "browser": "firefox"},
		}

		_, err := Of(&acct)
		require.ErrorIs(t, err, errBadLogin, mode)
	}

	for _, mode := range []string{"cookies", "cookies+google"} {
		tampered := accounts.Account{
			Kind: accounts.KindYouTube, Name: "yt", Extra: map[string]string{"mode": mode, "browser": "lynx"},
		}

		_, err := Of(&tampered)
		require.ErrorIs(t, err, browsers.ErrUnknown, mode)
	}

	server := accounts.Account{Kind: accounts.KindSubsonic, Name: "attic", Extra: map[string]string{"mode": "google"}}
	_, err := Of(&server)
	require.ErrorIs(t, err, errOtherKind)

	assert.Equal(t, "no account", Login{}.Summary())
	assert.Empty(t, Login{}.Extra())
	assert.Empty(t, browsers.Title(""))
}

// TestKeepsGoogle covers a source that keeps every Google credential, and one that keeps some or
// none of them. A source of another kind whose credentials share the fields' names keeps none.
func TestKeepsGoogle(t *testing.T) {
	t.Parallel()

	kept := accounts.Account{Kind: accounts.KindYouTube, Name: "yt", Fields: GoogleFields()}
	assert.True(t, KeepsGoogle(&kept))

	partial := accounts.Account{Kind: accounts.KindYouTube, Name: "yt", Fields: []string{signin.FieldClientID}}
	assert.False(t, KeepsGoogle(&partial))
	assert.False(t, KeepsGoogle(&accounts.Account{Kind: accounts.KindYouTube, Name: "yt"}))

	soundcloud := accounts.Account{Kind: accounts.KindSoundCloud, Name: "sc", Fields: GoogleFields()}
	assert.False(t, KeepsGoogle(&soundcloud), "a SoundCloud source's app shares the fields' names")
}

// TestNeedsYtdlp covers the sources that work only with yt-dlp. Those read a browser's cookies, whether
// they use a Google account too or not.
func TestNeedsYtdlp(t *testing.T) {
	t.Parallel()

	firefox := &browsers.Cookies{Browser: "firefox", Profile: ""}

	assert.True(t, Login{Cookies: firefox}.NeedsYtdlp())
	assert.True(t, Login{Cookies: firefox, Google: true}.NeedsYtdlp())
	assert.False(t, Login{Google: true}.NeedsYtdlp())
	assert.False(t, Login{}.NeedsYtdlp())
}

// TestCookiesInputs covers the inputs that name a browser and its profile and the ones that read
// no cookies. It also covers the room each leaves for a Google account's client.
func TestCookiesInputs(t *testing.T) {
	t.Parallel()

	brave := CookiesInputs(&browsers.Cookies{Browser: "brave", Profile: "Work"})
	assert.Equal(t, map[string]string{FieldBrowser: "brave", FieldProfile: "Work"}, brave.Text)
	assert.NotNil(t, brave.Secrets)

	none := CookiesInputs(nil)
	assert.Equal(t, map[string]string{FieldBrowser: ""}, none.Text)
}

// TestGoogleFields covers the credential fields of a Google account, with a fresh list from each
// call.
func TestGoogleFields(t *testing.T) {
	t.Parallel()

	fields := GoogleFields()
	assert.Equal(t, []string{signin.FieldClientID, signin.FieldClientSecret, signin.FieldRefreshToken}, fields)

	fields[0] = "changed"
	assert.Equal(t, signin.FieldClientID, GoogleFields()[0])
}
