// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package source

import (
	"bytes"
	"crypto/md5"
	"encoding/hex"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/internal/secrets"
	"github.com/nicholas-fedor/gofi/internal/session"
	"github.com/nicholas-fedor/gofi/internal/sources/accounts"
	"github.com/nicholas-fedor/gofi/internal/sources/subsonic"
)

// The fake server's account.
const (
	// password is the account's password.
	password = "correct horse"
	// apiKey is a key the server accepts.
	apiKey = "key-123"
)

// navidrome is a fake Navidrome that accepts the test password as a token, or the API key.
//
// Parameters:
//   - t: the test.
//
// Returns:
//   - *httptest.Server: the server.
func navidrome(t *testing.T) *httptest.Server {
	t.Helper()

	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		query := r.URL.Query()
		sum := md5.Sum([]byte(password + query.Get("s")))

		w.Header().Set("Content-Type", "application/json")

		if query.Get("t") != hex.EncodeToString(sum[:]) && query.Get("apiKey") != apiKey {
			_, _ = w.Write([]byte(`{"subsonic-response":{"status":"failed","error":{"code":40,"message":"no"}}}`))

			return
		}

		_, _ = w.Write([]byte(`{"subsonic-response":{"status":"ok","version":"1.16.1","type":"navidrome",
			"serverVersion":"0.53.3","openSubsonic":true}}`))
	}))

	t.Cleanup(server.Close)

	return server
}

// TestAddReservedName covers every add command refusing the name of the local music folders,
// in any case, before it asks for anything or opens the secrets store, which is down here.
// Nothing is added.
func TestAddReservedName(t *testing.T) {
	t.Parallel()

	// tests lists each add command, run with the given name.
	tests := []struct {
		// add runs the command.
		add func(t *testing.T, out *bytes.Buffer, sess *session.Session, name string, opts *options) error
		// name names the case.
		name string
		// source is the name the source is added under.
		source string
	}{
		{
			name: "subsonic", source: "local",
			add: func(t *testing.T, out *bytes.Buffer, sess *session.Session, name string, opts *options) error {
				t.Helper()

				return addSubsonic(t.Context(), out, sess, name, "https://music.example",
					subsonicLogin{User: "nick", APIKey: false}, opts)
			},
		},
		{
			name: "jellyfin", source: "Local",
			add: func(t *testing.T, out *bytes.Buffer, sess *session.Session, name string, opts *options) error {
				t.Helper()

				return addJellyfin(t.Context(), out, sess, name, "https://jellyfin.example", nickLogin(), opts)
			},
		},
		{
			name: "plex", source: "LOCAL",
			add: func(t *testing.T, out *bytes.Buffer, sess *session.Session, name string, opts *options) error {
				t.Helper()

				return addPlex(t.Context(), out, sess, name, plexLogin{TV: "http://127.0.0.1:1"}, opts)
			},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			sess, store, opts := fixture(t)
			store.SetDown(true)

			var out bytes.Buffer
			require.ErrorIs(t, tt.add(t, &out, sess, tt.source, opts), accounts.ErrReservedName)
			assert.Empty(t, out.String())

			all, err := accounts.List(t.Context(), sess.Store)
			require.NoError(t, err)
			assert.Empty(t, all)
		})
	}
}

// TestAddSubsonicAPIKey covers adding a server with an API key.
func TestAddSubsonicAPIKey(t *testing.T) {
	t.Parallel()

	server := navidrome(t)
	sess, store, opts := fixture(t, apiKey)

	var out bytes.Buffer
	require.NoError(t, addSubsonic(t.Context(), &out, sess, "home", server.URL, subsonicLogin{User: "", APIKey: true}, opts))
	assert.Len(t, store.Items(), 1)
}

// TestAddSubsonicRefusals covers the ways an add fails before anything is stored: no user, an
// unavailable store, no answer, a bad URL and a refused login.
func TestAddSubsonicRefusals(t *testing.T) {
	t.Parallel()

	server := navidrome(t)
	ctx := t.Context()
	user := subsonicLogin{User: "nick", APIKey: false}

	var out bytes.Buffer

	sess, store, opts := fixture(t, "wrong", password)
	require.ErrorIs(t, addSubsonic(ctx, &out, sess, "home", server.URL, subsonicLogin{}, opts), ErrNoUser)
	require.ErrorIs(t, addSubsonic(ctx, &out, sess, "home", server.URL, user, opts), subsonic.ErrBadCredentials)
	require.ErrorIs(t, addSubsonic(ctx, &out, sess, "home", "music.example", user, opts), subsonic.ErrBadURL)
	require.ErrorIs(t, addSubsonic(ctx, &out, sess, "home", server.URL, user, opts), errNoAnswer)

	keyless := subsonicLogin{User: "", APIKey: true}
	require.ErrorIs(t, addSubsonic(ctx, &out, sess, "home", server.URL, keyless, opts), errNoAnswer)

	store.SetDown(true)
	require.ErrorIs(t, addSubsonic(ctx, &out, sess, "home", server.URL, user, opts), secrets.ErrUnavailable)

	_, err := accounts.Find(ctx, sess.Store, "home")
	require.ErrorIs(t, err, accounts.ErrNoAccount, "nothing was added")
}
