// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package remote

import (
	"path/filepath"
	"strconv"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/internal/accounts"
	"github.com/nicholas-fedor/gofi/internal/httpx"
	"github.com/nicholas-fedor/gofi/internal/secrets"
	"github.com/nicholas-fedor/gofi/internal/secrets/secretstest"
	"github.com/nicholas-fedor/gofi/internal/sources"
	"github.com/nicholas-fedor/gofi/internal/sources/jellyfin"
	"github.com/nicholas-fedor/gofi/internal/sources/plex"
	"github.com/nicholas-fedor/gofi/internal/sources/subsonic"
	"github.com/nicholas-fedor/gofi/internal/store"
)

// TestConnect covers building a server from stored credentials, which sends no request, then
// checking it, and the ways it fails: a key the server refuses, credentials missing from the
// store, an unknown kind, a bad address, an account without credential fields, and a server
// that went away.
func TestConnect(t *testing.T) {
	t.Parallel()

	server := navidrome(t)
	_, creds, acct := fixture(t, server.URL)
	ctx := t.Context()

	connected, err := Connect(ctx, creds, &acct, httpx.NewClient())
	require.NoError(t, err)

	software, err := connected.Describe(ctx)
	require.NoError(t, err)
	assert.Equal(t, "navidrome", software)

	require.NoError(t, creds.Set(ctx, secrets.Item(acct.ID, "apikey"), secrets.New("wrong")))

	refused, err := Connect(ctx, creds, &acct, httpx.NewClient())
	require.NoError(t, err)

	_, err = refused.Describe(ctx)
	require.ErrorIs(t, err, subsonic.ErrBadCredentials)

	require.NoError(t, creds.Delete(ctx, secrets.Item(acct.ID, "apikey")))

	_, err = Connect(ctx, creds, &acct, httpx.NewClient())
	require.ErrorIs(t, err, secrets.ErrNotFound)

	other := acct
	other.Kind = "jukebox"

	_, err = Connect(ctx, creds, &other, httpx.NewClient())
	require.ErrorIs(t, err, ErrUnknownKind)

	require.NoError(t, creds.Set(ctx, secrets.Item(acct.ID, "apikey"), secrets.New(testKey)))

	bad := acct
	bad.URL = "music.example"

	_, err = Connect(ctx, creds, &bad, httpx.NewClient())
	require.ErrorIs(t, err, subsonic.ErrBadURL)

	keyless := acct
	keyless.Fields = []string{}

	_, err = Connect(ctx, creds, &keyless, httpx.NewClient())
	require.Error(t, err, "no credential fields")

	server.Close()

	_, err = connected.Describe(ctx)
	require.Error(t, err)
}

// TestRegister covers every server account coming back in name order with its server or the
// reason it has none, a YouTube account left out, only the servers that connect registering
// their playback sources under their keys, no server being contacted, and a database that
// cannot list the accounts.
func TestRegister(t *testing.T) {
	t.Parallel()

	db, err := store.Open(t.Context(), filepath.Join(t.TempDir(), "gofi.db"), store.Options{Migrations: nil})
	require.NoError(t, err)

	t.Cleanup(func() { _ = db.Close() })

	creds := secretstest.NewMemory()
	ctx := t.Context()

	add := func(acct *accounts.Account, fields map[string]secrets.Secret) accounts.Account {
		added, addErr := accounts.Add(ctx, db, creds, acct, fields)
		require.NoError(t, addErr)

		return added
	}

	home := add(&accounts.Account{Kind: accounts.KindSubsonic, Name: "home", URL: "http://music.invalid", Server: "navidrome"},
		map[string]secrets.Secret{"apikey": secrets.New(testKey)})
	add(&accounts.Account{
		Kind: accounts.KindJellyfin, Name: "den", URL: "http://jellyfin.invalid",
		Extra: map[string]string{jellyfin.ExtraDevice: "device-1"},
	}, map[string]secrets.Secret{jellyfin.FieldToken: secrets.New("tok")})
	attic := add(&accounts.Account{
		Kind: accounts.KindPlex, Name: "attic", URL: "http://plex.invalid:32400", Server: accounts.KindPlex,
		Extra: map[string]string{plex.ExtraClient: "client-1", plex.ExtraMachine: "machine-1"},
	}, map[string]secrets.Secret{plex.FieldToken: secrets.New("t"), plex.FieldAccount: secrets.New("a")})
	// A YouTube or SoundCloud account is no server, so it is left out.
	add(&accounts.Account{Kind: accounts.KindYouTube, Name: "youtube", URL: "https://www.youtube.com"}, nil)
	add(&accounts.Account{Kind: accounts.KindSoundCloud, Name: "soundcloud", URL: "https://soundcloud.com"},
		map[string]secrets.Secret{"refresh-token": secrets.New("r")})

	client, count := countingClient()
	registered := recorder{}

	conns, err := Register(ctx, db, creds, registered, client)
	require.NoError(t, err)
	require.Len(t, conns, 3)

	assert.Equal(t, []string{"attic", "den", "home"}, []string{conns[0].Acct.Name, conns[1].Acct.Name, conns[2].Acct.Name})
	require.NoError(t, conns[0].Err)
	assert.NotNil(t, conns[0].Server)
	require.ErrorIs(t, conns[1].Err, accounts.ErrMissingDetails, "den has no user ID")
	assert.Nil(t, conns[1].Server)
	require.NoError(t, conns[2].Err)
	assert.Equal(t, home.ID, conns[2].Acct.ID)

	assert.Len(t, registered, 2)
	assert.Contains(t, registered, "plex:"+strconv.FormatInt(attic.ID, 10))
	assert.Contains(t, registered, "navidrome:"+strconv.FormatInt(home.ID, 10))
	assert.Zero(t, count.total(), "connecting sends no request")

	require.NoError(t, db.Close())

	conns, err = Register(ctx, db, creds, recorder{}, client)
	require.Error(t, err)
	assert.Nil(t, conns)
}

// TestEnlist covers one account joining the registrar under its key when its server builds,
// and one whose credentials are gone coming back with the reason and registering nothing.
func TestEnlist(t *testing.T) {
	t.Parallel()

	server := navidrome(t)
	_, creds, acct := fixture(t, server.URL)
	registered := recorder{}

	conn := Enlist(t.Context(), creds, &acct, registered, httpx.NewClient())
	require.NoError(t, conn.Err)
	assert.NotNil(t, conn.Server)
	assert.Equal(t, acct.ID, conn.Acct.ID)
	assert.Contains(t, registered, acct.Key())

	require.NoError(t, creds.Delete(t.Context(), secrets.Item(acct.ID, "apikey")))

	missing := recorder{}
	conn = Enlist(t.Context(), creds, &acct, missing, httpx.NewClient())
	require.ErrorIs(t, conn.Err, sources.ErrSignIn)
	assert.Nil(t, conn.Server)
	assert.Empty(t, missing)
}
