// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package tui

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/internal/accounts"
	"github.com/nicholas-fedor/gofi/internal/secrets"
	"github.com/nicholas-fedor/gofi/internal/secrets/secretstest"
	"github.com/nicholas-fedor/gofi/internal/sources/remote"
)

// jellyfinServerToken is the token the fake Jellyfin hands out.
const jellyfinServerToken = "jf-token-5"

// jellyfinFake starts a fake Jellyfin that approves Quick Connect at once, takes nick's
// password, and names itself, closed when the test ends.
func jellyfinFake(t *testing.T) *httptest.Server {
	t.Helper()

	authorized := `{"User":{"Id":"user-5","Name":"nick"},"AccessToken":"` + jellyfinServerToken + `"}`

	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")

		switch r.URL.Path {
		case "/QuickConnect/Enabled":
			_, _ = w.Write([]byte("true"))
		case "/QuickConnect/Initiate":
			_, _ = w.Write([]byte(`{"Secret":"qc-5","Code":"` + boardQuickCode + `"}`))
		case "/QuickConnect/Connect":
			_, _ = w.Write([]byte(`{"Authenticated":true}`))
		case "/Users/AuthenticateWithQuickConnect":
			_, _ = w.Write([]byte(authorized))
		case "/Users/AuthenticateByName":
			var body map[string]string

			_ = json.NewDecoder(r.Body).Decode(&body)
			if body["Pw"] != boardPassword {
				w.WriteHeader(http.StatusUnauthorized)

				return
			}

			_, _ = w.Write([]byte(authorized))
		case "/System/Info":
			_, _ = w.Write([]byte(`{"ServerName":"den","Version":"10.11.0"}`))
		default:
			http.NotFound(w, r)
		}
	}))
	t.Cleanup(server.Close)

	return server
}

// linkAdmin returns an admin whose secrets store opens to creds, signing in to Plex through
// tv, with the sources it registers.
func linkAdmin(t *testing.T, creds secrets.Store, tv string) (*accountAdmin, registered) {
	t.Helper()

	admin, _, sources := serverAdmin(t, func(context.Context) (secrets.Store, error) { return creds, nil })
	admin.plexTV = tv

	return admin, sources
}

// TestAccountAdminJellyfin covers adding Jellyfin servers through Quick Connect and with a
// password, named Jellyfin and Jellyfin-2 and registered, keeping only their tokens, then
// signing in to one again both ways, which keeps its ID.
func TestAccountAdminJellyfin(t *testing.T) {
	t.Parallel()

	server, creds, ctx := jellyfinFake(t), secretstest.NewMemory(), t.Context()
	admin, sources := linkAdmin(t, creds, "")

	qc, err := admin.StartJellyfin(ctx, server.URL)
	require.NoError(t, err)
	assert.Equal(t, boardQuickCode, qc.Code())

	first, err := admin.AddJellyfin(ctx, qc)
	require.NoError(t, err)
	require.NoError(t, first.Err)
	assert.Equal(t, jellyfinSourceName, first.Acct.Name)

	second, err := admin.AddJellyfinPassword(ctx, server.URL, "nick", boardSecret())
	require.NoError(t, err)
	assert.Equal(t, "Jellyfin-2", second.Acct.Name)
	assert.Len(t, sources, 2)

	for item, value := range creds.Items() {
		assert.Equal(t, jellyfinServerToken, value.Reveal(), "only the token is stored, %s", item)
	}

	key := remote.Key(&first.Acct)

	again, err := admin.StartJellyfin(ctx, server.URL)
	require.NoError(t, err)

	relinked, err := admin.RelinkJellyfin(ctx, key, again)
	require.NoError(t, err)
	assert.Equal(t, first.Acct.ID, relinked.Acct.ID)

	relinked, err = admin.RelinkJellyfinPassword(ctx, key, server.URL, "nick", boardSecret())
	require.NoError(t, err)
	assert.Equal(t, first.Acct.ID, relinked.Acct.ID)

	_, err = admin.AddJellyfinPassword(ctx, server.URL, "nick", secrets.New("wrong"))
	require.Error(t, err)

	_, err = admin.RelinkJellyfinPassword(ctx, "jellyfin:99", server.URL, "nick", boardSecret())
	require.ErrorIs(t, err, accounts.ErrNoAccount)
}

// TestAccountAdminRelinkSubsonic covers signing in to a Subsonic server again, which keeps its
// ID, and a refused password.
func TestAccountAdminRelinkSubsonic(t *testing.T) {
	t.Parallel()

	server, creds, ctx := navidromeFake(t), secretstest.NewMemory(), t.Context()
	admin, _ := linkAdmin(t, creds, "")

	added, _, err := admin.AddSubsonic(ctx, server.URL, "nick", boardSecret())
	require.NoError(t, err)

	relinked, err := admin.RelinkSubsonic(ctx, remote.Key(&added.Acct), server.URL, "nick", boardSecret())
	require.NoError(t, err)
	assert.Equal(t, added.Acct.ID, relinked.Acct.ID)

	_, err = admin.RelinkSubsonic(ctx, remote.Key(&added.Acct), server.URL, "nick", secrets.New("wrong"))
	require.Error(t, err)
}

// TestAccountAdminSignInsFailClosed covers every sign-in refusing to start with no secrets
// store, so the user approves nothing that cannot be kept.
func TestAccountAdminSignInsFailClosed(t *testing.T) {
	t.Parallel()

	admin, _, _ := serverAdmin(t, nil)
	ctx := t.Context()

	_, err := admin.StartJellyfin(ctx, "https://jf.example")
	require.ErrorIs(t, err, errNoSecrets)

	_, err = admin.StartPlex(ctx)
	require.ErrorIs(t, err, errNoSecrets)

	_, err = admin.AddJellyfinPassword(ctx, "https://jf.example", "nick", boardSecret())
	require.ErrorIs(t, err, errNoSecrets)

	_, err = admin.RelinkSubsonic(ctx, "navidrome:1", "https://music.example", "nick", boardSecret())
	require.ErrorIs(t, err, errNoSecrets)

	assert.True(t, strings.HasPrefix(signInDialogTitle("Den"), "Sign in to"))
}
