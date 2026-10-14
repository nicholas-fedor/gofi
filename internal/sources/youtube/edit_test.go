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

// TestUpdateModes covers switching one YouTube source through every mode in place: no account
// to cookies, a new browser and profile, to a Google account through the device flow, from
// Google back to cookies, which deletes the client and the refresh token, and to no account.
// The source keeps its ID, name and key throughout, so its queued and playlist entries stay its
// own, and only a switch that has credentials to delete opens the secrets store.
func TestUpdateModes(t *testing.T) {
	t.Parallel()

	ctx := t.Context()
	db, creds := openDB(t), secretstest.NewMemory()

	added, err := AddAnonymous(ctx, db, "YouTube")
	require.NoError(t, err)

	key := remote.Key(&added)

	cookies, err := Update(ctx, db, nil, &added, Login{
		Cookies: Cookies{Browser: "Zen", Profile: " Work "}, Channel: "", Mode: ModeCookies,
	})
	require.NoError(t, err, "a switch with nothing to delete never opens the store")
	assert.Equal(t, map[string]string{"mode": "cookies", "browser": "zen", "profile": "Work"}, cookies.Extra)

	cookies, err = Update(ctx, db, nil, &cookies, Login{
		Cookies: Cookies{Browser: "brave", Profile: ""}, Channel: "", Mode: ModeCookies,
	})
	require.NoError(t, err)

	found, err := accounts.Find(ctx, db, "YouTube")
	require.NoError(t, err)
	assert.Equal(t, map[string]string{"mode": "cookies", "browser": "brave"}, found.Extra)

	login, err := LoginOf(&found)
	require.NoError(t, err)
	assert.Equal(t, "cookies from Brave", login.Summary())

	api := googletest.New(t, &googletest.Options{Channel: "nick"})
	link := startTestLink(t, api)
	require.NoError(t, link.Wait(ctx, time.Millisecond))

	googled, err := link.Relink(ctx, db, creds, &found)
	require.NoError(t, err)
	assert.Equal(t, "nick", googled.User)
	assert.Len(t, creds.Items(), 3, "the client and the refresh token are stored")

	_, err = Update(ctx, db, nil, &googled, Login{
		Cookies: Cookies{Browser: "firefox", Profile: ""},
		Channel: "", Mode: ModeCookies,
	})
	require.ErrorIs(t, err, secrets.ErrUnavailable, "the Google secrets cannot be left behind")

	back, err := Update(ctx, db, creds, &googled, Login{
		Cookies: Cookies{Browser: "firefox", Profile: ""}, Channel: "nick", Mode: ModeCookies,
	})
	require.NoError(t, err)
	assert.Empty(t, back.User, "the channel goes with the Google account")
	assert.Empty(t, back.Fields)
	assert.Empty(t, creds.Items(), "the client and the refresh token are deleted")

	none, err := Update(ctx, db, nil, &back, Login{
		Cookies: Cookies{Browser: "x", Profile: "y"}, Channel: "",
		Mode: ModeNone,
	})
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

// TestUpdateRefusals covers the switches Update does not record: to a Google account, which
// signs in through the device flow, to a mode gofi does not know, to a browser it does not read,
// and to a fork's profile given as a path. None changes the account.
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
		{name: "google", login: Login{Cookies: Cookies{}, Channel: "", Mode: ModeGoogle}, want: ErrGoogleLink},
		{name: "unknown mode", login: Login{Cookies: Cookies{}, Channel: "", Mode: Mode(9)}, want: ErrBadLogin},
		{
			name: "unknown browser", login: Login{Cookies: Cookies{Browser: "netscape"}, Channel: "", Mode: ModeCookies},
			want: ErrBadBrowser,
		},
		{
			name: "fork path", login: Login{
				Cookies: Cookies{Browser: "zen", Profile: "/home/me/.zen/x"}, Channel: "", Mode: ModeCookies,
			},
			want: ErrForkProfilePath,
		},
	} {
		_, err = Update(ctx, db, nil, &added, tc.login)
		require.ErrorIs(t, err, tc.want, tc.name)
	}

	gone := added
	gone.ID = added.ID + 100

	_, err = Update(ctx, db, nil, &gone, Login{Cookies: Cookies{}, Channel: "", Mode: ModeNone})
	require.ErrorIs(t, err, accounts.ErrNoAccount)

	found, err := accounts.Find(ctx, db, "yt")
	require.NoError(t, err)
	assert.Equal(t, map[string]string{"mode": "cookies", "browser": "firefox"}, found.Extra)
}
