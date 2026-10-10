// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package sourcecli

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/internal/accounts"
	"github.com/nicholas-fedor/gofi/internal/sources/jellyfin"
	"github.com/nicholas-fedor/gofi/internal/sources/remote"
)

// jellyfinToken is the token the fake Jellyfin hands out.
const jellyfinToken = "jf-token-123"

// fakeJellyfin answers logins with the test password and describes itself to the token.
//
// Parameters:
//   - t: the test.
//
// Returns:
//   - *httptest.Server: the server.
func fakeJellyfin(t *testing.T, approve bool) *httptest.Server {
	t.Helper()

	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")

		switch r.URL.Path {
		case "/QuickConnect/Enabled":
			_, _ = w.Write([]byte("true"))

			return
		case "/QuickConnect/Initiate":
			_, _ = w.Write([]byte(`{"Secret":"qc-1","Code":"482193"}`))

			return
		case "/QuickConnect/Connect":
			_, _ = w.Write([]byte(`{"Authenticated":` + strconv.FormatBool(approve) + `}`))

			return
		case "/Users/AuthenticateWithQuickConnect":
			_, _ = w.Write([]byte(`{"User":{"Id":"u1","Name":"nick"},"AccessToken":"` + jellyfinToken + `"}`))

			return
		default:
			// The password login and the calls that need the token follow.
		}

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

		if r.URL.Path != "/System/Info" {
			w.WriteHeader(http.StatusNotFound)

			return
		}

		_, _ = w.Write([]byte(`{"ServerName":"den","Version":"10.11.0"}`))
	}))

	t.Cleanup(server.Close)

	return server
}

// TestJellyfinLifecycle covers adding a Jellyfin server, which stores only the token and keeps
// the user and device IDs as details, then testing it.
func TestJellyfinLifecycle(t *testing.T) {
	t.Parallel()

	server := fakeJellyfin(t, true)
	sess, store, opts := fixture(t, password)
	ctx := t.Context()

	var out bytes.Buffer

	require.NoError(t, AddJellyfin(ctx, &out, sess, "den", server.URL, nickLogin(), opts))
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
}

// TestAddJellyfinRefusals covers no user, a wrong password, a bad URL and an unavailable
// secrets store, none of which add anything.
func TestAddJellyfinRefusals(t *testing.T) {
	t.Parallel()

	server := fakeJellyfin(t, true)
	sess, store, opts := fixture(t, "wrong")
	ctx := t.Context()

	var out bytes.Buffer

	require.ErrorIs(t, AddJellyfin(ctx, &out, sess, "den", server.URL, &JellyfinLogin{}, opts), ErrNoJellyfinUser)
	require.ErrorIs(t, AddJellyfin(ctx, &out, sess, "den", server.URL, nickLogin(), opts), jellyfin.ErrBadCredentials)
	require.Error(t, AddJellyfin(ctx, &out, sess, "den", server.URL, nickLogin(), opts), "no answers left")

	_, _, opts = fixture(t, password)
	require.ErrorIs(t, AddJellyfin(ctx, &out, sess, "den", "jf.example", nickLogin(), opts), jellyfin.ErrBadURL)

	store.SetDown(true)

	_, downStore, downOpts := fixture(t, password)
	downStore.SetDown(true)
	require.Error(t, AddJellyfin(ctx, &out, sess, "den", server.URL, nickLogin(), downOpts))

	_, err := accounts.Find(ctx, sess.Store, "den")
	require.ErrorIs(t, err, accounts.ErrNoAccount)
}

// nickLogin returns a password login as nick.
func nickLogin() *JellyfinLogin {
	return &JellyfinLogin{User: "nick", Poll: 0, Wait: 0, QuickConnect: false}
}

// TestAddJellyfinQuickConnect covers adding a server through Quick Connect: the code shown to
// approve, no password asked, and only the token stored. A code nobody approves in time adds
// nothing.
func TestAddJellyfinQuickConnect(t *testing.T) {
	t.Parallel()

	sess, store, opts := fixture(t)
	ctx := t.Context()

	var out bytes.Buffer

	login := &JellyfinLogin{User: "", Poll: time.Millisecond, Wait: 5 * time.Second, QuickConnect: true}
	require.NoError(t, AddJellyfin(ctx, &out, sess, "den", fakeJellyfin(t, true).URL, login, opts))
	assert.Contains(t, out.String(), "482193")
	assert.Contains(t, out.String(), "Added den (jellyfin 10.11.0).")

	items := store.Items()
	require.Len(t, items, 1)

	for _, value := range items {
		assert.Equal(t, jellyfinToken, value.Reveal())
	}

	login.Wait = 20 * time.Millisecond
	require.ErrorIs(t, AddJellyfin(ctx, &out, sess, "slow", fakeJellyfin(t, false).URL, login, opts), ErrNotApproved)

	_, err := accounts.Find(ctx, sess.Store, "slow")
	require.ErrorIs(t, err, accounts.ErrNoAccount)
}
