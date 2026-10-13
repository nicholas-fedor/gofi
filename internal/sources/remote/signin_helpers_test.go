// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package remote

import (
	"context"
	"fmt"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/nicholas-fedor/gofi/internal/accounts"
	"github.com/nicholas-fedor/gofi/internal/secrets"
	"github.com/nicholas-fedor/gofi/internal/sources"
	"github.com/nicholas-fedor/gofi/internal/sources/httpx"
)

// serverCalls returns one of each call of a connected server that sends it a request, opening a
// track through its playback source included.
//
// Parameters:
//   - ctx: bounds the calls.
//   - server: the server.
//
// Returns:
//   - map[string]func() error: the calls by name.
func serverCalls(ctx context.Context, server Server) map[string]func() error {
	return map[string]func() error{
		"describe": func() error {
			_, err := server.Describe(ctx)

			return err
		},
		"albums": func() error {
			_, err := server.Albums(ctx, sources.AlbumQuery{Artist: "", Offset: 0, Limit: 2})

			return err
		},
		"album tracks": func() error {
			_, err := server.AlbumTracks(ctx, "320")

			return err
		},
		"search": func() error {
			_, err := server.Search(ctx, "album", 5)

			return err
		},
		"artists": func() error {
			_, err := listArtists(ctx, server, sources.ListQuery{Offset: 0, Limit: 2})

			return err
		},
		"tracks": func() error {
			_, err := listTracks(ctx, server, sources.ListQuery{Offset: 0, Limit: 2})

			return err
		},
		"playlists": func() error {
			_, err := listPlaylists(ctx, server, sources.ListQuery{Offset: 0, Limit: 2})

			return err
		},
		"playlist tracks": func() error {
			// Plex refuses a key that is not all digits before any request, so the ref is one.
			_, err := playlistTracks(ctx, server, "320")

			return err
		},
		"open": func() error {
			_, err := server.Source().Open(ctx, "330")

			return err
		},
		"art": func() error {
			_, _, err := server.Art(ctx, "320")

			return err
		},
	}
}

// statusServer starts a server that answers every request with status, closed when the test
// ends.
//
// Parameters:
//   - t: the test.
//   - status: the HTTP status of every response.
//
// Returns:
//   - string: the server's address.
func statusServer(t *testing.T, status int) string {
	t.Helper()

	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(status)
	}))
	t.Cleanup(server.Close)

	return server.URL
}

// subsonicAnswering returns how a sign-in case connects to a Subsonic server that answers every
// request with status and the JSON body, as a server or the proxy in front of it refuses the
// credentials.
//
// Parameters:
//   - status: the HTTP status of every response.
//   - body: the JSON body of every response, or "" for none.
//
// Returns:
//   - func(t *testing.T) (secrets.Store, accounts.Account, *http.Client): the connect function.
func subsonicAnswering(status int, body string) func(t *testing.T) (secrets.Store, accounts.Account, *http.Client) {
	return func(t *testing.T) (secrets.Store, accounts.Account, *http.Client) {
		t.Helper()

		server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
			w.Header().Set("Content-Type", "application/json")
			w.WriteHeader(status)
			_, _ = w.Write([]byte(body))
		}))
		t.Cleanup(server.Close)

		_, creds, acct := fixture(t, server.URL)

		return creds, acct, httpx.NewClient()
	}
}

// subsonicError returns the body of a Subsonic error response with code.
//
// Parameters:
//   - code: the Subsonic error code, such as 40 for a wrong password.
//
// Returns:
//   - string: the JSON body.
func subsonicError(code int) string {
	return fmt.Sprintf(`{"subsonic-response":{"status":"failed","error":{"code":%d,"message":"refused"}}}`, code)
}

// unreachableClient returns an HTTP client for remote sources whose requests never reach a
// server.
//
// Returns:
//   - *http.Client: the client, failing every request with [errUnreachable].
func unreachableClient() *http.Client {
	client := httpx.NewClient()
	client.Transport = unreachable{}

	return client
}
