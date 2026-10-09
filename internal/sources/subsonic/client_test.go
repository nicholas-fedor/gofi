// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package subsonic

import (
	"net/http"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/internal/secrets"
	"github.com/nicholas-fedor/gofi/internal/sources/httpx"
)

// TestNew covers accepted server URLs and the ones refused.
func TestNew(t *testing.T) {
	t.Parallel()

	client, err := New("https://user:pw@music.example/sub/?x=1", Auth{}, httpx.NewClient())
	require.NoError(t, err)
	assert.Equal(t, "https://music.example/sub", client.base.String(), "user info and query are dropped")

	for _, bad := range []string{"music.example", "ftp://music.example", "https://", "::"} {
		_, err = New(bad, Auth{}, httpx.NewClient())
		require.ErrorIs(t, err, ErrBadURL, bad)
	}
}

// TestPing covers a ping with good credentials describing the server, a wrong password, a server
// that cannot check tokens, an API key, and no credentials at all.
func TestPing(t *testing.T) {
	t.Parallel()

	server := fakeServer(t, func(w http.ResponseWriter, r *http.Request) {
		assert.Equal(t, "/rest/ping", r.URL.Path)
		writeJSON(w, `{"subsonic-response":{"status":"ok","version":"1.16.1","type":"navidrome",
			"serverVersion":"0.53.3","openSubsonic":true}}`)
	})

	got, err := newClient(t, server, testPassword).Ping(t.Context())
	require.NoError(t, err)
	assert.Equal(t, Server{Type: "navidrome", Version: "0.53.3", API: "1.16.1", OpenSubsonic: true}, got)

	_, err = newClient(t, server, "wrong").Ping(t.Context())
	require.ErrorIs(t, err, ErrBadCredentials)

	keyed, err := New(server.URL, APIKeyAuth(secrets.New(testAPIKey)), httpx.NewClient())
	require.NoError(t, err)

	_, err = keyed.Ping(t.Context())
	require.NoError(t, err)

	none, err := New(server.URL, Auth{}, httpx.NewClient())
	require.NoError(t, err)

	_, err = none.Ping(t.Context())
	require.ErrorIs(t, err, ErrNoCredentials)
}

// TestResponseErrors covers the server error codes gofi tells apart, a body that is not
// Subsonic JSON, a failed status without an error, an HTTP failure, and a dead server whose
// error leaves the credentials out.
func TestResponseErrors(t *testing.T) {
	t.Parallel()

	bodies := map[string]string{
		"/rest/ping":    `{"subsonic-response":{"status":"failed","error":{"code":41,"message":"no tokens"}}}`,
		"/rest/search3": `{"subsonic-response":{"status":"failed","error":{"code":70,"message":"gone"}}}`,
		"/rest/getUser": `{"subsonic-response":{"status":"failed","error":{"code":0,"message":"odd"}}}`,
		"/rest/odd":     `{"subsonic-response":{"status":"failed"}}`,
		"/rest/html":    `<html>`,
	}

	server := fakeServer(t, func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/rest/broken" {
			http.Error(w, "boom", http.StatusInternalServerError)

			return
		}

		writeJSON(w, bodies[r.URL.Path])
	})
	client := newClient(t, server, testPassword)
	ctx := t.Context()

	_, err := client.Ping(ctx)
	require.ErrorIs(t, err, ErrTokenUnsupported)

	_, err = client.Search(ctx, "gone", 1, 1, 1)
	require.ErrorIs(t, err, ErrNotFound)

	_, err = client.call(ctx, "getUser", nil)

	var apiErr *APIError
	require.ErrorAs(t, err, &apiErr)
	assert.Equal(t, "getUser: server error 0: odd", err.Error())
	require.NotErrorIs(t, err, ErrNotFound)

	_, err = client.call(ctx, "odd", nil)
	require.ErrorIs(t, err, ErrBadResponse)

	_, err = client.call(ctx, "html", nil)
	require.ErrorIs(t, err, ErrBadResponse)

	_, err = client.call(ctx, "broken", nil)
	require.ErrorIs(t, err, ErrBadResponse)

	server.Close()

	_, err = client.Ping(ctx)
	require.Error(t, err)
	assert.NotContains(t, err.Error(), client.auth.Token.Reveal(), "the token stays out of errors")
	assert.NotContains(t, err.Error(), "t=", "the query stays out of errors")
}
