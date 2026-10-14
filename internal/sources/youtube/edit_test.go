// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package youtube

import (
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/internal/accounts"
	"github.com/nicholas-fedor/gofi/internal/secrets"
	"github.com/nicholas-fedor/gofi/internal/secrets/secretstest"
	"github.com/nicholas-fedor/gofi/internal/sources/remote"
	"github.com/nicholas-fedor/gofi/internal/sources/youtube/google/googletest"
)

// TestUpdateWays covers turning one YouTube source's ways on and off in place: cookies on and
// to a new browser and profile, a Google account beside them through the device flow, which
// keeps the cookies, the cookies off and on again while the Google account stays, which never
// opens the secrets store, the Google account off, which deletes the client and the refresh
// token and keeps the cookies, and no account. The source keeps its ID, name and key throughout,
// so its queued and playlist entries stay its own.
func TestUpdateWays(t *testing.T) {
	t.Parallel()

	ctx := t.Context()
	db, creds := openDB(t), secretstest.NewMemory()

	added, err := AddAnonymous(ctx, db, "YouTube")
	require.NoError(t, err)

	key := remote.Key(&added)

	cookies, err := Update(ctx, db, nil, &added, Login{
		Cookies: &Cookies{Browser: "Zen", Profile: " Work "}, Channel: "", Google: false,
	})
	require.NoError(t, err, "a switch with nothing to delete never opens the store")
	assert.Equal(t, map[string]string{"mode": "cookies", "browser": "zen", "profile": "Work"}, cookies.Extra)

	cookies, err = Update(ctx, db, nil, &cookies, Login{
		Cookies: &Cookies{Browser: "brave", Profile: ""}, Channel: "", Google: false,
	})
	require.NoError(t, err)

	found, err := accounts.Find(ctx, db, "YouTube")
	require.NoError(t, err)
	assert.Equal(t, map[string]string{"mode": "cookies", "browser": "brave"}, found.Extra)

	api := googletest.New(t, &googletest.Options{Channel: "nick"})
	link := startTestLink(t, api)
	require.NoError(t, link.Wait(ctx, time.Millisecond))

	both, err := link.Relink(ctx, db, creds, &found)
	require.NoError(t, err)
	assert.Equal(t, "nick", both.User)
	assert.Equal(t, map[string]string{"mode": "cookies+google", "browser": "brave"}, both.Extra,
		"signing in keeps the cookies")
	assert.Len(t, creds.Items(), 3, "the client and the refresh token are stored")

	google, err := Update(ctx, db, nil, &both, Login{Cookies: nil, Channel: "", Google: true})
	require.NoError(t, err, "keeping the Google account never opens the store")
	assert.Equal(t, map[string]string{"mode": "google"}, google.Extra)
	assert.Equal(t, "nick", google.User, "the channel stays with the Google account")
	assert.Len(t, google.Fields, 3)

	both, err = Update(ctx, db, nil, &google, Login{
		Cookies: &Cookies{Browser: "Firefox", Profile: ""}, Channel: "", Google: true,
	})
	require.NoError(t, err)
	assertLogin(t, &both, "cookies from Firefox · Google account · nick")
	assert.Len(t, creds.Items(), 3)

	firefox := &Cookies{Browser: "firefox", Profile: ""}

	_, err = Update(ctx, db, nil, &both, Login{Cookies: firefox, Channel: "", Google: false})
	require.ErrorIs(t, err, secrets.ErrUnavailable, "the Google secrets cannot be left behind")

	back, err := Update(ctx, db, creds, &both, Login{Cookies: firefox, Channel: "nick", Google: false})
	require.NoError(t, err)
	assert.Empty(t, back.User, "the channel goes with the Google account")
	assert.Empty(t, back.Fields)
	assert.Empty(t, creds.Items(), "the client and the refresh token are deleted")
	assertLogin(t, &back, "cookies from Firefox")

	none, err := Update(ctx, db, nil, &back, Login{Cookies: nil, Channel: "", Google: false})
	require.NoError(t, err)
	assert.Empty(t, none.Extra)

	found, err = accounts.Find(ctx, db, "YouTube")
	require.NoError(t, err)
	assert.Equal(t, added.ID, found.ID)
	assert.Equal(t, key, remote.Key(&found), "queued and playlist entries keep their source")
	assert.Empty(t, found.Extra)
	assert.Empty(t, found.User)
	assert.Empty(t, found.Fields)
}

// TestUpdateRefusals covers the switches Update does not record: adding a Google account, which
// signs in through the device flow, a browser it does not read, and a fork's profile given as a
// path. None changes the account.
func TestUpdateRefusals(t *testing.T) {
	t.Parallel()

	ctx := t.Context()
	db := openDB(t)

	added, err := AddCookies(ctx, db, "yt", Cookies{Browser: "firefox", Profile: ""})
	require.NoError(t, err)

	for _, tc := range []struct {
		name  string
		login Login
		want  error
	}{
		{name: "google", login: Login{Cookies: nil, Channel: "", Google: true}, want: ErrGoogleLink},
		{
			name: "google and cookies", login: Login{Cookies: &Cookies{Browser: "firefox"}, Channel: "", Google: true},
			want: ErrGoogleLink,
		},
		{
			name: "unknown browser", login: Login{Cookies: &Cookies{Browser: "netscape"}, Channel: "", Google: false},
			want: ErrBadBrowser,
		},
		{
			name: "fork path", login: Login{
				Cookies: &Cookies{Browser: "zen", Profile: "/home/me/.zen/x"}, Channel: "", Google: false,
			},
			want: ErrForkProfilePath,
		},
	} {
		_, err = Update(ctx, db, nil, &added, tc.login)
		require.ErrorIs(t, err, tc.want, tc.name)
	}

	gone := added
	gone.ID = added.ID + 100

	_, err = Update(ctx, db, nil, &gone, Login{Cookies: nil, Channel: "", Google: false})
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
