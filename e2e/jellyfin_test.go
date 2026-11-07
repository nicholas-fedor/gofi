// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

//go:build e2e

package e2e

import (
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/e2e/fixture"
	"github.com/nicholas-fedor/gofi/internal/httpx"
	"github.com/nicholas-fedor/gofi/internal/media"
	"github.com/nicholas-fedor/gofi/internal/secrets"
	"github.com/nicholas-fedor/gofi/internal/source/jellyfin"
)

// jellyfinClient starts a fake Jellyfin server with [fixture.RemoteLibrary], closed when the test ends.
// It returns the fake with gofi's own Jellyfin client for it, signed out.
//
// Parameters:
//   - t: the test.
//
// Returns:
//   - *Jellyfin: the fake.
//   - *jellyfin.Client: the client.
func jellyfinClient(t *testing.T) (*Jellyfin, *jellyfin.Client) {
	t.Helper()

	server := NewJellyfin(fixture.RemoteLibrary())
	t.Cleanup(server.Close)

	client, err := jellyfin.New(server.URL(), "e2e-device", secrets.Secret{}, httpx.NewClient())
	require.NoError(t, err)

	return server, client
}

// TestJellyfinSignIns covers the fake's sign-ins through gofi's own Jellyfin client:
//   - a wrong password is refused.
//   - a right one hands out the token the server then accepts.
//   - a revoked token is refused.
//   - a Quick Connect sign-in stays pending until approved, for its own secret only. Then it
//     hands out a new token.
func TestJellyfinSignIns(t *testing.T) {
	t.Parallel()

	server, client := jellyfinClient(t)
	ctx := t.Context()

	_, err := client.Login(ctx, server.User, secrets.New("wrong"))
	require.ErrorIs(t, err, jellyfin.ErrBadCredentials)

	login, err := client.Login(ctx, server.User, secrets.New(server.Password))
	require.NoError(t, err)
	assert.Equal(t, server.Token(), login.Token.Reveal())

	info, err := client.Info(ctx)
	require.NoError(t, err)
	assert.Equal(t, jellyfin.Info{Name: "E2e", Version: "10.11.0"}, info)

	server.Revoke()

	_, err = client.Info(ctx)
	require.ErrorIs(t, err, jellyfin.ErrBadCredentials)

	qc, err := client.StartQuickConnect(ctx)
	require.NoError(t, err)
	assert.Equal(t, server.Code, qc.Code)

	approved, err := client.CheckQuickConnect(ctx, &qc)
	require.NoError(t, err)
	assert.False(t, approved)

	_, err = client.FinishQuickConnect(ctx, &qc)
	require.ErrorIs(t, err, jellyfin.ErrBadCredentials, "a sign-in not approved yet is refused")

	_, err = client.CheckQuickConnect(ctx, &jellyfin.QuickConnectCode{Secret: secrets.New("other"), Code: ""})
	require.ErrorIs(t, err, jellyfin.ErrNotFound)

	server.Approve()

	approved, err = client.CheckQuickConnect(ctx, &qc)
	require.NoError(t, err)
	assert.True(t, approved)

	again, err := client.FinishQuickConnect(ctx, &qc)
	require.NoError(t, err)
	assert.NotEqual(t, login.Token.Reveal(), again.Token.Reveal())
	assert.Equal(t, server.Token(), again.Token.Reveal())

	_, err = client.Info(ctx)
	require.NoError(t, err)
}

// TestJellyfinAlbums covers the fake's album pages through gofi's own Jellyfin client:
//   - a page past the first, with the total and each album's length.
//   - the albums refused without a token.
//   - no other kind of item listed.
func TestJellyfinAlbums(t *testing.T) {
	t.Parallel()

	server, client := jellyfinClient(t)
	ctx := t.Context()
	page := media.AlbumQuery{Artist: "", Offset: 1, Limit: 5, Sort: media.SortAdded}

	_, _, err := client.Albums(ctx, "e2e-user", page)
	require.ErrorIs(t, err, jellyfin.ErrBadCredentials)

	_, err = client.Login(ctx, server.User, secrets.New(server.Password))
	require.NoError(t, err)

	albums, total, err := client.Albums(ctx, "e2e-user", page)
	require.NoError(t, err)
	assert.Equal(t, 2, total)
	require.Len(t, albums, 1)
	assert.Equal(t, "Heligoland", albums[0].Name)
	assert.Equal(t, "Massive Attack", albums[0].AlbumArtist)
	assert.Equal(t, 4*time.Minute+57*time.Second, albums[0].Length())

	_, err = client.AlbumTracks(ctx, "e2e-user", "album-1")
	require.ErrorIs(t, err, jellyfin.ErrBadResponse)
}
