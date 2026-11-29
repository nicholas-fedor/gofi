// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package jellyfintest

import (
	"io"
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/e2e/fixture"
	"github.com/nicholas-fedor/gofi/internal/catalog"
	"github.com/nicholas-fedor/gofi/internal/httpx"
	"github.com/nicholas-fedor/gofi/internal/secrets"
	"github.com/nicholas-fedor/gofi/internal/signin"
	"github.com/nicholas-fedor/gofi/internal/source/jellyfin/api"
)

// jellyfinClient starts a fake Jellyfin server with [fixture.RemoteLibrary], closed when the test ends.
// It returns the fake with gofi's own Jellyfin client for it, signed out.
//
// Parameters:
//   - t: the test.
//
// Returns:
//   - *Fake: the fake.
//   - *api.Client: the client.
func jellyfinClient(t *testing.T) (*Fake, *api.Client) {
	t.Helper()

	server := New(fixture.RemoteLibrary())
	t.Cleanup(server.Close)

	client, err := api.New(server.URL(), testDevice, secrets.Secret{}, httpx.NewClient())
	require.NoError(t, err)

	return server, client
}

// testDevice is the device gofi's client signs in as.
const testDevice = "e2e-device"

// refusedSignIn is how gofi's Jellyfin client words a refused password or token.
const refusedSignIn = "the server refused the user name, password or token"

// passwordClient signs in to the fake with a password through gofi's own Jellyfin sign-in.
//
// Parameters:
//   - t: the test.
//   - server: the fake.
//
// Returns:
//   - *api.Client: a client that sends the token the fake handed out.
func passwordClient(t *testing.T, server *Fake) *api.Client {
	t.Helper()

	login, err := api.LogIn(t.Context(), server.URL(), testDevice, server.User, secrets.New(server.Password),
		httpx.NewClient())
	require.NoError(t, err)

	client, err := api.New(server.URL(), testDevice, login.Auth.Token, httpx.NewClient())
	require.NoError(t, err)

	return client
}

// quickConnectCall makes one Quick Connect request to the fake, as Jellyfin's API takes it.
//
// Parameters:
//   - t: the test.
//   - method: the request method.
//   - target: the address, query included.
//   - body: the JSON body, or "" for none.
//
// Returns:
//   - int: the response status.
//   - string: the response body.
func quickConnectCall(t *testing.T, method, target, body string) (int, string) {
	t.Helper()

	req, err := http.NewRequestWithContext(t.Context(), method, target, strings.NewReader(body))
	require.NoError(t, err)

	resp, err := http.DefaultClient.Do(req)
	require.NoError(t, err)

	defer func() { _ = resp.Body.Close() }()

	sent, err := io.ReadAll(resp.Body)
	require.NoError(t, err)

	return resp.StatusCode, string(sent)
}

// TestJellyfinSignIns covers the fake's sign-ins, through gofi's own Jellyfin sign-in and as
// Jellyfin's API takes them:
//   - a wrong password is refused.
//   - a right one hands out the token the server then accepts.
//   - a revoked token is refused.
//   - a Quick Connect sign-in stays pending until approved, for its own secret only, and cannot
//     finish before. Then it hands out a new token.
func TestJellyfinSignIns(t *testing.T) {
	t.Parallel()

	server := New(fixture.RemoteLibrary())
	t.Cleanup(server.Close)

	ctx := t.Context()

	_, err := api.LogIn(ctx, server.URL(), testDevice, server.User, secrets.New("wrong"), httpx.NewClient())
	require.ErrorIs(t, err, signin.ErrRefused)
	require.EqualError(t, err, "log in: /Users/AuthenticateByName: "+refusedSignIn)

	login, err := api.LogIn(ctx, server.URL(), testDevice, server.User, secrets.New(server.Password),
		httpx.NewClient())
	require.NoError(t, err)
	assert.Equal(t, server.Token(), login.Auth.Token.Reveal())
	assert.Equal(t, api.Info{Name: "E2e", Version: "10.11.0"}, login.Info)

	client, err := api.New(server.URL(), testDevice, login.Auth.Token, httpx.NewClient())
	require.NoError(t, err)

	server.Revoke()

	_, err = client.Info(ctx)
	require.ErrorIs(t, err, signin.ErrRefused)
	require.EqualError(t, err, "/System/Info: "+refusedSignIn)

	qc, err := api.StartQuickConnect(ctx, server.URL(), testDevice, httpx.NewClient())
	require.NoError(t, err)
	assert.Equal(t, server.Code, qc.Code())

	status, state := quickConnectCall(t, http.MethodGet, server.URL()+"/QuickConnect/Connect?secret="+server.Secret, "")
	require.Equal(t, http.StatusOK, status)
	assert.JSONEq(t, `{"Secret":"`+server.Secret+`","Code":"`+server.Code+`","Authenticated":false}`, state)

	status, _ = quickConnectCall(t, http.MethodPost, server.URL()+"/Users/AuthenticateWithQuickConnect",
		`{"Secret":"`+server.Secret+`"}`)
	assert.Equal(t, http.StatusUnauthorized, status, "a sign-in not approved yet is refused")

	status, _ = quickConnectCall(t, http.MethodGet, server.URL()+"/QuickConnect/Connect?secret=other", "")
	assert.Equal(t, http.StatusNotFound, status)

	server.Approve()

	again, err := qc.Wait(ctx, time.Millisecond)
	require.NoError(t, err)
	assert.NotEqual(t, login.Auth.Token.Reveal(), again.Auth.Token.Reveal())
	assert.Equal(t, server.Token(), again.Auth.Token.Reveal())
	assert.Equal(t, api.Info{Name: "E2e", Version: "10.11.0"}, again.Info)
}

// TestJellyfinAlbums covers the fake's album pages through gofi's own Jellyfin client:
//   - a page past the first, with the total and each album's length.
//   - the albums refused without a token.
//   - no other kind of item listed.
func TestJellyfinAlbums(t *testing.T) {
	t.Parallel()

	server, client := jellyfinClient(t)
	ctx := t.Context()
	page := catalog.AlbumQuery{Artist: "", Offset: 1, Limit: 5, Sort: catalog.SortAdded}

	_, _, err := client.Albums(ctx, "e2e-user", page)
	require.ErrorIs(t, err, signin.ErrRefused)
	require.EqualError(t, err, "albums: /Items: "+refusedSignIn)

	client = passwordClient(t, server)

	albums, total, err := client.Albums(ctx, "e2e-user", page)
	require.NoError(t, err)
	assert.Equal(t, 2, total)
	require.Len(t, albums, 1)
	assert.Equal(t, "Heligoland", albums[0].Name)
	assert.Equal(t, "Massive Attack", albums[0].AlbumArtist)
	assert.Equal(t, 4*time.Minute+57*time.Second, albums[0].Length())

	_, err = client.AlbumTracks(ctx, "e2e-user", "album-1")
	require.EqualError(t, err, "album tracks: /Items: not a Jellyfin server response: HTTP 400")
}
