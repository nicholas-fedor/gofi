// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package youtube

import (
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/internal/secrets"
	"github.com/nicholas-fedor/gofi/internal/secrets/secretstest"
	"github.com/nicholas-fedor/gofi/internal/sources/accounts"
	"github.com/nicholas-fedor/gofi/internal/sources/youtube/browsers"
	"github.com/nicholas-fedor/gofi/internal/sources/youtube/google/googletest"
)

// TestUpdateWays covers turning one YouTube source's ways on and off in place: cookies on and
// to a new browser and profile, a Google account beside them through the device flow, which
// keeps the cookies, the cookies off and on again while the Google account stays, the Google
// account off, which keeps its client and refresh token in the secrets store, unused, and on
// again with no new sign-in, then forgetting it, which deletes them, and no account. Only the
// device flow and forgetting open the secrets store. The source keeps its ID, name and key
// throughout, so its queued and playlist entries stay its own.
func TestUpdateWays(t *testing.T) {
	t.Parallel()

	ctx := t.Context()
	db, creds := openDB(t), secretstest.NewMemory()

	added, err := AddAnonymous(ctx, db, "YouTube")
	require.NoError(t, err)

	key := added.Key()

	cookies, err := Update(ctx, db, &added, Login{
		Cookies: &browsers.Cookies{Browser: "Zen", Profile: " Work "}, Channel: "", Google: false,
	})
	require.NoError(t, err)
	assert.Equal(t, map[string]string{"mode": "cookies", "browser": "zen", "profile": "Work"}, cookies.Extra)

	cookies, err = Update(ctx, db, &cookies, Login{
		Cookies: &browsers.Cookies{Browser: "brave", Profile: ""}, Channel: "", Google: false,
	})
	require.NoError(t, err)

	found, err := accounts.Find(ctx, db, "YouTube")
	require.NoError(t, err)
	assert.Equal(t, map[string]string{"mode": "cookies", "browser": "brave"}, found.Extra)
	assert.False(t, KeepsGoogle(&found))

	api := googletest.New(t, &googletest.Options{Channel: "nick"})
	link := startTestLink(t, api)
	require.NoError(t, link.Wait(ctx, time.Millisecond))

	both, err := link.Relink(ctx, db, creds, &found)
	require.NoError(t, err)
	assert.Equal(t, "nick", both.User)
	assert.Equal(t, map[string]string{"mode": "cookies+google", "browser": "brave"}, both.Extra,
		"signing in keeps the cookies")
	assert.Len(t, creds.Items(), 3, "the client and the refresh token are stored")

	google, err := Update(ctx, db, &both, Login{Cookies: nil, Channel: "", Google: true})
	require.NoError(t, err)
	assert.Equal(t, map[string]string{"mode": "google"}, google.Extra)
	assert.Equal(t, "nick", google.User, "the channel stays with the Google account")
	assert.Len(t, google.Fields, 3)

	both, err = Update(ctx, db, &google, Login{
		Cookies: &browsers.Cookies{Browser: "Firefox", Profile: ""}, Channel: "", Google: true,
	})
	require.NoError(t, err)
	assertLogin(t, &both, "cookies from Firefox · Google account · nick")

	firefox := &browsers.Cookies{Browser: "firefox", Profile: ""}

	off, err := Update(ctx, db, &both, Login{Cookies: firefox, Channel: "nick", Google: false})
	require.NoError(t, err)
	assertLogin(t, &off, "cookies from Firefox")
	assert.Equal(t, map[string]string{"mode": "cookies", "browser": "firefox"}, off.Extra, "only the mode changes")
	assert.Len(t, off.Fields, 3, "the Google credentials stay")
	assert.Len(t, creds.Items(), 3, "the store keeps them, unused")
	assert.True(t, KeepsGoogle(&off))

	on, err := Update(ctx, db, &off, Login{Cookies: firefox, Channel: "", Google: true})
	require.NoError(t, err, "checking Google again reuses the kept sign-in")
	assertLogin(t, &on, "cookies from Firefox · Google account · nick")
	assert.Len(t, creds.Items(), 3)

	_, err = ForgetGoogle(ctx, db, nil, &on, Login{Cookies: firefox, Channel: "", Google: false})
	require.ErrorIs(t, err, secrets.ErrUnavailable, "the Google secrets cannot be left behind")

	back, err := ForgetGoogle(ctx, db, creds, &on, Login{Cookies: firefox, Channel: "nick", Google: true})
	require.NoError(t, err)
	assert.Empty(t, back.User, "the channel goes with the Google account")
	assert.Empty(t, back.Fields)
	assert.Empty(t, creds.Items(), "the client and the refresh token are deleted")
	assertLogin(t, &back, "cookies from Firefox")

	_, err = Update(ctx, db, &back, Login{Cookies: firefox, Channel: "", Google: true})
	require.ErrorIs(t, err, ErrGoogleLink, "a forgotten Google account signs in again")

	none, err := ForgetGoogle(ctx, db, nil, &back, Login{Cookies: nil, Channel: "", Google: false})
	require.NoError(t, err, "forgetting with nothing kept never opens the store")
	assert.Empty(t, none.Extra)

	found, err = accounts.Find(ctx, db, "YouTube")
	require.NoError(t, err)
	assert.Equal(t, added.ID, found.ID)
	assert.Equal(t, key, found.Key(), "queued and playlist entries keep their source")
	assert.Empty(t, found.Extra)
	assert.Empty(t, found.User)
	assert.Empty(t, found.Fields)
}

// TestUpdateRefusals covers the switches Update does not record: adding a Google account the
// source keeps no credentials for, which signs in through the device flow, a browser it does not read, and a fork's profile given as a
// path. None changes the account.
func TestUpdateRefusals(t *testing.T) {
	t.Parallel()

	ctx := t.Context()
	db := openDB(t)

	added, err := AddCookies(ctx, db, "yt", browsers.Cookies{Browser: "firefox", Profile: ""})
	require.NoError(t, err)

	for _, tc := range []struct {
		name  string
		login Login
		want  error
	}{
		{name: "google", login: Login{Cookies: nil, Channel: "", Google: true}, want: ErrGoogleLink},
		{
			name: "google and cookies", login: Login{Cookies: &browsers.Cookies{Browser: "firefox"}, Channel: "", Google: true},
			want: ErrGoogleLink,
		},
		{
			name: "unknown browser", login: Login{Cookies: &browsers.Cookies{Browser: "netscape"}, Channel: "", Google: false},
			want: browsers.ErrUnknown,
		},
		{
			name: "fork path", login: Login{
				Cookies: &browsers.Cookies{Browser: "zen", Profile: "/home/me/.zen/x"}, Channel: "", Google: false,
			},
			want: browsers.ErrForkProfilePath,
		},
	} {
		_, err = Update(ctx, db, &added, tc.login)
		require.ErrorIs(t, err, tc.want, tc.name)
	}

	gone := added
	gone.ID = added.ID + 100

	_, err = Update(ctx, db, &gone, Login{Cookies: nil, Channel: "", Google: false})
	require.ErrorIs(t, err, accounts.ErrNoAccount)

	found, err := accounts.Find(ctx, db, "yt")
	require.NoError(t, err)
	assert.Equal(t, map[string]string{"mode": "cookies", "browser": "firefox"}, found.Extra)
}

// assertLogin checks how an account reads back.
//
// Parameters:
//   - t: the test.
//   - acct: the account.
//   - summary: its sign-in's summary.
func assertLogin(t *testing.T, acct *accounts.Account, summary string) {
	t.Helper()

	login, err := LoginOf(acct)
	require.NoError(t, err)
	assert.Equal(t, summary, login.Summary())
}

// TestChanged covers working out how a source reaches the account after a change: a way the
// change names turns on, off or to another browser, a way it does not name stays, new cookies win
// over dropping them, and an account whose recorded sign-in gofi cannot read starts from none.
func TestChanged(t *testing.T) {
	t.Parallel()

	both := map[string]string{"mode": "cookies+google", "browser": "brave", "profile": ""}
	zen := &browsers.Cookies{Browser: "zen", Profile: "Work"}

	// tests lists each account, change, and the sign-in it gives.
	tests := []struct {
		// extra is what the account records of its sign-in.
		extra map[string]string
		// name names the case.
		name string
		// wantBrowser is the browser the cookies come from, or "" for none.
		wantBrowser string
		// change is the change.
		change Change
		// wantMode is the sign-in's mode.
		wantMode Mode
	}{
		{name: "nothing named", extra: both, wantMode: ModeBoth, wantBrowser: "brave"},
		{name: "new browser", extra: both, change: Change{Cookies: zen}, wantMode: ModeBoth, wantBrowser: "zen"},
		{name: "drop cookies", extra: both, change: Change{DropCookies: true}, wantMode: ModeGoogle},
		{name: "drop google", extra: both, change: Change{DropGoogle: true}, wantMode: ModeCookies, wantBrowser: "brave"},
		{
			name: "new cookies win", extra: both, change: Change{Cookies: zen, DropCookies: true},
			wantMode: ModeBoth, wantBrowser: "zen",
		},
		{name: "cookies on", extra: nil, change: Change{Cookies: zen}, wantMode: ModeCookies, wantBrowser: "zen"},
		{name: "unreadable", extra: map[string]string{"mode": "smoke"}, wantMode: ModeNone},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			acct := accounts.Account{ID: 1, Kind: accounts.KindYouTube, Name: "yt", User: "nick", Extra: tt.extra}

			got := Changed(&acct, tt.change)
			assert.Equal(t, tt.wantMode, got.Mode())
			assert.Empty(t, got.Channel)

			if tt.wantBrowser == "" {
				assert.Nil(t, got.Cookies)

				return
			}

			require.NotNil(t, got.Cookies)
			assert.Equal(t, tt.wantBrowser, got.Cookies.Browser)
		})
	}

	acct := accounts.Account{ID: 1, Kind: accounts.KindYouTube, Name: "yt", Extra: nil}
	got := Changed(&acct, Change{Cookies: zen, DropCookies: false, DropGoogle: false})
	got.Cookies.Profile = "Other"
	assert.Equal(t, "Work", zen.Profile, "the sign-in holds its own copy of the cookies")
}
