// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package sourcecli

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/internal/accounts"
	"github.com/nicholas-fedor/gofi/internal/sources/jellyfin"
	"github.com/nicholas-fedor/gofi/internal/sources/remote"
)

// jellyfinToken is the token the fake Jellyfin hands out.
const jellyfinToken = "jf-token-123"

// fakeJellyfin answers logins with the test password and serves an empty library to the token.
//
// Parameters:
//   - t: the test.
//
// Returns:
//   - *httptest.Server: the server.
func fakeJellyfin(t *testing.T) *httptest.Server {
	t.Helper()

	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")

		if r.URL.Path == "/Users/AuthenticateByName" {
			var body map[string]string

			_ = json.NewDecoder(r.Body).Decode(&body)
			if body["Pw"] != password {
				w.WriteHeader(http.StatusUnauthorized)

				return
			}

			_, _ = w.Write([]byte(`{"User":{"Id":"u1","Name":"nick"},"AccessToken":"` + jellyfinToken + `"}`))

			return
		}

		if !strings.Contains(r.Header.Get("Authorization"), jellyfinToken) {
			w.WriteHeader(http.StatusUnauthorized)

			return
		}

		switch r.URL.Path {
		case "/System/Info":
			_, _ = w.Write([]byte(`{"ServerName":"den","Version":"10.11.0"}`))
		case "/Items":
			_, _ = w.Write([]byte(`{"Items":[{"Id":"j1","Name":"Teardrop","Album":"Mezzanine",
				"AlbumArtist":"Massive Attack","Container":"mp3","RunTimeTicks":3290000000}]}`))
		default:
			w.WriteHeader(http.StatusNotFound)
		}
	}))

	t.Cleanup(server.Close)

	return server
}

// TestJellyfinLifecycle covers adding a Jellyfin server, which stores only the token and keeps
// the user and device IDs as details, then testing and syncing it.
func TestJellyfinLifecycle(t *testing.T) {
	t.Parallel()

	server := fakeJellyfin(t)
	sess, store, opts := fixture(t, password)
	ctx := t.Context()

	var out bytes.Buffer

	require.NoError(t, AddJellyfin(ctx, &out, sess, "den", server.URL, "nick", opts))
	assert.Equal(t, "Added den (jellyfin 10.11.0).\n", out.String())

	items := store.Items()
	require.Len(t, items, 1)

	for _, value := range items {
		assert.Equal(t, jellyfinToken, value.Reveal(), "only the token is stored")
	}

	acct, err := accounts.Find(ctx, sess.Store, "den")
	require.NoError(t, err)
	assert.Equal(t, "u1", acct.Extra[remote.ExtraJellyfinUser])
	assert.True(t, strings.HasPrefix(acct.Extra[remote.ExtraJellyfinDevice], "gofi-"))

	out.Reset()
	require.NoError(t, Test(ctx, &out, sess, "den", opts))
	assert.Equal(t, "den works (jellyfin).\n", out.String())

	out.Reset()
	require.NoError(t, Sync(ctx, &out, sess, "den", opts))
	assert.Equal(t, "den: 1 songs (1 added, 0 updated, 0 removed)\n", out.String())
}

// TestAddJellyfinRefusals covers no user, a wrong password, a bad URL and an unavailable
// secrets store, none of which add anything.
func TestAddJellyfinRefusals(t *testing.T) {
	t.Parallel()

	server := fakeJellyfin(t)
	sess, store, opts := fixture(t, "wrong")
	ctx := t.Context()

	var out bytes.Buffer

	require.ErrorIs(t, AddJellyfin(ctx, &out, sess, "den", server.URL, "", opts), ErrNoUser)
	require.ErrorIs(t, AddJellyfin(ctx, &out, sess, "den", server.URL, "nick", opts), jellyfin.ErrBadCredentials)
	require.Error(t, AddJellyfin(ctx, &out, sess, "den", server.URL, "nick", opts), "no answers left")

	_, _, opts = fixture(t, password)
	require.ErrorIs(t, AddJellyfin(ctx, &out, sess, "den", "jf.example", "nick", opts), jellyfin.ErrBadURL)

	store.SetDown(true)

	_, downStore, downOpts := fixture(t, password)
	downStore.SetDown(true)
	require.Error(t, AddJellyfin(ctx, &out, sess, "den", server.URL, "nick", downOpts))

	_, err := accounts.Find(ctx, sess.Store, "den")
	require.ErrorIs(t, err, accounts.ErrNoAccount)
}
