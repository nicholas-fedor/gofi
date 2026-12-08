// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package api

import (
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/e2e/fake/subsonictest"
	"github.com/nicholas-fedor/gofi/internal/accounts"
	"github.com/nicholas-fedor/gofi/internal/httpx"
	"github.com/nicholas-fedor/gofi/internal/httpx/httpxtest"
	"github.com/nicholas-fedor/gofi/internal/secrets"
	"github.com/nicholas-fedor/gofi/internal/signin"
	"github.com/nicholas-fedor/gofi/internal/source"
)

// TestNew covers accepted server URLs and the ones refused.
func TestNew(t *testing.T) {
	t.Parallel()

	client, err := New("https://user:pw@music.example/sub/?x=1", Auth{}, httpx.NewClient())
	require.NoError(t, err)
	assert.Equal(t, "https://music.example/sub", client.base.String(), "user info and query are dropped")

	for _, bad := range []string{"music.example", "ftp://music.example", "https://", "::"} {
		_, err = New(bad, Auth{}, httpx.NewClient())
		require.ErrorIs(t, err, errBadURL, bad)
	}
}

// TestPing covers a ping with good credentials describing the server. It also covers a wrong
// password, a server that cannot check tokens, an API key and no credentials at all.
func TestPing(t *testing.T) {
	t.Parallel()

	server := subsonictest.NewServer(t, func(w http.ResponseWriter, r *http.Request) {
		assert.Equal(t, "/rest/ping", r.URL.Path)
		subsonictest.WriteJSON(w, `{"subsonic-response":{"status":"ok","version":"1.16.1","type":"navidrome",
			"serverVersion":"0.53.3","openSubsonic":true}}`)
	})

	got, err := newClient(t, server, subsonictest.ServerPassword).Ping(t.Context())
	require.NoError(t, err)
	assert.Equal(t, Software{Type: "navidrome", Version: "0.53.3", API: "1.16.1", OpenSubsonic: true}, got)

	_, err = newClient(t, server, "wrong").Ping(t.Context())
	require.ErrorIs(t, err, errBadCredentials)

	keyed, err := New(server.URL, APIKeyAuth(secrets.New(subsonictest.CatalogKey)), httpx.NewClient())
	require.NoError(t, err)

	_, err = keyed.Ping(t.Context())
	require.NoError(t, err)

	none, err := New(server.URL, Auth{}, httpx.NewClient())
	require.NoError(t, err)

	_, err = none.Ping(t.Context())
	require.ErrorIs(t, err, errNoCredentials)
}

// TestResponseErrors covers the server error codes gofi tells apart and a body that is not
// Subsonic JSON. It also covers a failed status without an error and an HTTP failure. A dead
// server's error leaves the credentials out.
func TestResponseErrors(t *testing.T) {
	t.Parallel()

	bodies := map[string]string{
		"/rest/ping":    `{"subsonic-response":{"status":"failed","error":{"code":41,"message":"no tokens"}}}`,
		"/rest/search3": `{"subsonic-response":{"status":"failed","error":{"code":70,"message":"gone"}}}`,
		"/rest/getUser": `{"subsonic-response":{"status":"failed","error":{"code":0,"message":"odd"}}}`,
		"/rest/odd":     `{"subsonic-response":{"status":"failed"}}`,
		"/rest/html":    `<html>`,
	}

	server := subsonictest.NewServer(t, func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/rest/broken" {
			http.Error(w, "boom", http.StatusInternalServerError)

			return
		}

		subsonictest.WriteJSON(w, bodies[r.URL.Path])
	})
	client := newClient(t, server, subsonictest.ServerPassword)
	ctx := t.Context()

	_, err := client.Ping(ctx)
	require.ErrorIs(t, err, errTokenUnsupported)

	_, err = client.Search(ctx, "gone", 1, 1, 1)
	require.ErrorIs(t, err, ErrNotFound)

	_, err = client.call(ctx, "getUser", nil)

	var apiErr *APIError
	require.ErrorAs(t, err, &apiErr)
	assert.Equal(t, "getUser: server error 0: odd", err.Error())
	require.NotErrorIs(t, err, ErrNotFound)

	_, err = client.call(ctx, "odd", nil)
	require.ErrorIs(t, err, errBadResponse)

	_, err = client.call(ctx, "html", nil)
	require.ErrorIs(t, err, errBadResponse)

	_, err = client.call(ctx, "broken", nil)
	require.ErrorIs(t, err, errBadResponse)

	server.Close()

	_, err = client.Ping(ctx)
	require.Error(t, err)
	assert.NotContains(t, err.Error(), client.auth.Token.Reveal(), "the token stays out of errors")
	assert.NotContains(t, err.Error(), "t=", "the query stays out of errors")
}

// TestStatusFailure covers what a response with an error status means. The Subsonic error a
// server sends with it wins, so a code 40 or 41 sent with HTTP 401 keeps its meaning. A bare
// HTTP 401 is refused credentials, and an invalid API key is too. Any other status is a bad
// response. Streams and cover art read the status the same way.
func TestStatusFailure(t *testing.T) {
	t.Parallel()

	tests := []struct {
		// want is the error the call matches.
		want error
		// name names the case.
		name string
		// body is the response body.
		body string
		// status is the HTTP status.
		status int
	}{
		{name: "bare 401", status: http.StatusUnauthorized, body: "", want: errBadCredentials},
		{
			name: "401 with code 40", status: http.StatusUnauthorized, want: errBadCredentials,
			body: `{"subsonic-response":{"status":"failed","error":{"code":40,"message":"wrong"}}}`,
		},
		{
			name: "401 with code 41", status: http.StatusUnauthorized, want: errTokenUnsupported,
			body: `{"subsonic-response":{"status":"failed","error":{"code":41,"message":"no tokens"}}}`,
		},
		{
			name: "invalid API key", status: http.StatusOK, want: errBadCredentials,
			body: `{"subsonic-response":{"status":"failed","error":{"code":44,"message":"bad key"}}}`,
		},
		{name: "forbidden", status: http.StatusForbidden, body: "<html>", want: errBadResponse},
		{name: "server error", status: http.StatusInternalServerError, body: "boom", want: errBadResponse},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
				w.Header().Set("Content-Type", "application/json")
				w.WriteHeader(tt.status)
				_, _ = w.Write([]byte(tt.body))
			}))
			t.Cleanup(server.Close)

			client := newClient(t, server, subsonictest.ServerPassword)

			_, err := client.Ping(t.Context())
			require.ErrorIs(t, err, tt.want)

			_, err = client.FileRange(t.Context(), "s1", 0, -1) //nolint:bodyclose // The call fails, with no body.
			require.ErrorIs(t, err, tt.want)

			_, err = client.CoverArt(t.Context(), "al1", 0)
			require.ErrorIs(t, err, tt.want)
		})
	}
}

// redirectRefusal is how a guarded client words a redirect it refuses to follow.
const redirectRefusal = "refused a redirect that would take credentials to another server or to plain http"

// TestRedirectsKeepTheCredentials covers a server that redirects every request to another
// server, query and all. The redirect goes over plain http or from https to plain http. The
// request fails with a refusal that gives both addresses, and the other server receives no
// request. The error contains no credential, for a salted token and for an API key.
func TestRedirectsKeepTheCredentials(t *testing.T) {
	t.Parallel()

	token, err := TokenAuth(subsonictest.ServerUser, secrets.New(subsonictest.ServerPassword))
	require.NoError(t, err)

	for _, auth := range []Auth{token, APIKeyAuth(secrets.New(subsonictest.CatalogKey))} {
		for _, start := range []func(*testing.T, string, int) *httptest.Server{
			httpxtest.NewRedirect, httpxtest.NewTLSRedirect,
		} {
			rec := httpxtest.NewRecorder(t)
			origin := start(t, rec.URL(), http.StatusFound)

			client, err := New(origin.URL, auth, origin.Client())
			require.NoError(t, err)

			_, err = client.FileRange(t.Context(), "s1", 0, -1) //nolint:bodyclose // The call fails, with no body.
			require.EqualError(t, err, fmt.Sprintf(`stream: Get "%[2]s/rest/stream": %[3]s: %[1]s/rest/stream to %[2]s/rest/stream`,
				origin.URL, rec.URL(), redirectRefusal))

			_, err = client.Ping(t.Context())
			require.EqualError(t, err, fmt.Sprintf(`ping: Get "%[2]s/rest/ping": %[3]s: %[1]s/rest/ping to %[2]s/rest/ping`,
				origin.URL, rec.URL(), redirectRefusal))

			for _, secret := range []secrets.Secret{auth.Token, auth.Salt, auth.APIKey} {
				if !secret.Empty() {
					assert.NotContains(t, err.Error(), secret.Reveal())
				}
			}

			assert.Empty(t, rec.Requests(), "the other server hears nothing")

			// Without the guard the same redirect sends the credentials to the other server, which
			// shows the test can fail.
			leaks := httpxtest.NewRecorder(t)
			leaky := start(t, leaks.URL(), http.StatusFound)

			unguarded, err := New(leaky.URL, auth, leaky.Client())
			require.NoError(t, err)

			unguarded.http = leaky.Client()
			_, _ = unguarded.Ping(t.Context())
			assert.True(t, leaks.Carried(auth.Token.Reveal()+auth.APIKey.Reveal()))
		}
	}
}

// TestErrorsSignIn covers which of the server's failures a new sign-in fixes. It fixes missing,
// refused and unsupported credentials, whether named by their errors or by the server's error
// codes. It does not fix an operation the user is not allowed, a missing item, a response that
// is not the server's or an unknown error code.
func TestErrorsSignIn(t *testing.T) {
	t.Parallel()

	for err, signIn := range map[error]bool{
		errNoCredentials:                       true,
		errBadCredentials:                      true,
		errTokenUnsupported:                    true,
		&APIError{Code: 40, Message: "wrong"}:  true,
		&APIError{Code: 41, Message: "token"}:  true,
		&APIError{Code: 42, Message: "method"}: true,
		&APIError{Code: 43, Message: "both"}:   true,
		&APIError{Code: 44, Message: "apikey"}: true,
		&APIError{Code: 50, Message: "role"}:   false,
		&APIError{Code: 70, Message: "gone"}:   false,
		&APIError{Code: 0, Message: "other"}:   false,
		ErrNotFound:                            false,
		errBadResponse:                         false,
	} {
		assert.Equal(t, signIn, errors.Is(fmt.Errorf("ping: %w", err), source.ErrSignIn), "%v", err)
	}
}

// TestClientErrorCategories covers the client's failures falling in the categories a frontend
// words. Refused credentials ask for a new sign-in and read as refused, whether named by their
// error or by the server's code. A server that refuses the way gofi signs in asks for a new
// sign-in without reading as a wrong password. That covers no token logins, another sign-in
// method, and two methods in one request. A bad address is the address rule of every server. An
// operation the user is not allowed is refused to the account.
func TestClientErrorCategories(t *testing.T) {
	t.Parallel()

	require.ErrorIs(t, errBadCredentials, source.ErrSignIn)
	require.ErrorIs(t, errBadCredentials, signin.ErrRefused)
	require.ErrorIs(t, errTokenUnsupported, source.ErrSignIn)
	require.NotErrorIs(t, errTokenUnsupported, signin.ErrRefused)
	require.ErrorIs(t, &APIError{Code: 40, Message: "wrong"}, signin.ErrRefused)
	require.ErrorIs(t, &APIError{Code: 42, Message: "method"}, errMethodUnsupported)
	require.ErrorIs(t, errMethodUnsupported, source.ErrSignIn)
	require.NotErrorIs(t, errMethodUnsupported, signin.ErrRefused)
	require.ErrorIs(t, &APIError{Code: 43, Message: "both"}, errMethodConflict)
	require.ErrorIs(t, errMethodConflict, source.ErrSignIn)
	require.NotErrorIs(t, errMethodConflict, signin.ErrRefused)
	require.ErrorIs(t, errBadURL, accounts.ErrBadURL)
	require.ErrorIs(t, &APIError{Code: 50, Message: "role"}, source.ErrNotAllowed)
}
