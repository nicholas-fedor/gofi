// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package remote

import (
	"math"
	"path/filepath"
	"strconv"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/internal/accounts"
	"github.com/nicholas-fedor/gofi/internal/secrets"
	"github.com/nicholas-fedor/gofi/internal/secrets/secretstest"
	"github.com/nicholas-fedor/gofi/internal/sources"
	"github.com/nicholas-fedor/gofi/internal/sources/httpx"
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

// TestKey covers a source keyed by the server software recorded when it was added, and by its
// kind when the server did not say what it runs.
func TestKey(t *testing.T) {
	t.Parallel()

	assert.Equal(t, "navidrome:3", Key(&accounts.Account{Kind: "subsonic", Server: "navidrome", ID: 3}))
	assert.Equal(t, "subsonic:4", Key(&accounts.Account{Kind: "subsonic", ID: 4}))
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

	home := add(&accounts.Account{Kind: KindSubsonic, Name: "home", URL: "http://music.invalid", Server: "navidrome"},
		map[string]secrets.Secret{"apikey": secrets.New(testKey)})
	add(&accounts.Account{
		Kind: KindJellyfin, Name: "den", URL: "http://jellyfin.invalid",
		Extra: map[string]string{ExtraJellyfinDevice: "device-1"},
	}, map[string]secrets.Secret{FieldJellyfinToken: secrets.New("tok")})
	attic := add(&accounts.Account{
		Kind: KindPlex, Name: "attic", URL: "http://plex.invalid:32400", Server: KindPlex,
		Extra: map[string]string{ExtraPlexClient: "client-1", ExtraPlexMachine: "machine-1"},
	}, map[string]secrets.Secret{FieldPlexToken: secrets.New("t"), FieldPlexAccount: secrets.New("a")})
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
	require.ErrorIs(t, conns[1].Err, ErrMissingDetails, "den has no user ID")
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

// TestCheckAlbumQuery covers the album pages every server refuses before sending a request: a
// page that starts before the first album or holds none, and an order outside [AlbumSorts].
// Every order of [AlbumSorts] is accepted.
func TestCheckAlbumQuery(t *testing.T) {
	t.Parallel()

	// tests lists each album page and whether it is refused.
	tests := []struct {
		// name names the case.
		name string
		// query is the page to check.
		query sources.AlbumQuery
		// wantErr is whether the page is refused with ErrBadAlbumQuery.
		wantErr bool
	}{
		{name: "first page", query: sources.AlbumQuery{Artist: "", Offset: 0, Limit: 1}},
		{name: "later page of an artist", query: sources.AlbumQuery{Artist: "ar1", Offset: 200, Limit: 100}},
		{name: "negative offset", query: sources.AlbumQuery{Artist: "", Offset: -1, Limit: 1}, wantErr: true},
		{name: "no limit", query: sources.AlbumQuery{Artist: "", Offset: 0, Limit: 0}, wantErr: true},
		{name: "negative limit", query: sources.AlbumQuery{Artist: "", Offset: 0, Limit: -5}, wantErr: true},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			err := checkAlbumQuery(tt.query)
			if tt.wantErr {
				require.ErrorIs(t, err, ErrBadAlbumQuery)

				return
			}

			require.NoError(t, err)
		})
	}

	for _, sort := range AlbumSorts() {
		require.NoError(t, checkAlbumQuery(sources.AlbumQuery{Artist: "", Offset: 0, Limit: 1, Sort: sort}), sort.String())
	}

	err := checkAlbumQuery(sources.AlbumQuery{Artist: "", Offset: 0, Limit: 1, Sort: sources.AlbumSort(99)})
	require.ErrorIs(t, err, sources.ErrUnsupportedSort)
	assert.ErrorContains(t, err, "AlbumSort(99)")
}

// TestWindow covers cutting one page out of a whole listing, including pages that run past its
// end and a limit too large to add to the offset.
func TestWindow(t *testing.T) {
	t.Parallel()

	items := []int{1, 2, 3, 4, 5}

	// tests lists each page cut out of the five items.
	tests := []struct {
		// name names the case.
		name string
		// want are the items on the page.
		want []int
		// offset is how many items come before the page.
		offset int
		// limit is the most items the page holds.
		limit int
	}{
		{name: "first page", offset: 0, limit: 2, want: []int{1, 2}},
		{name: "middle page", offset: 2, limit: 2, want: []int{3, 4}},
		{name: "short last page", offset: 3, limit: 5, want: []int{4, 5}},
		{name: "at the end", offset: 5, limit: 1, want: []int{}},
		{name: "past the end", offset: 9, limit: 1, want: []int{}},
		{name: "no bound", offset: 1, limit: math.MaxInt, want: []int{2, 3, 4, 5}},
		{name: "full page", offset: 0, limit: 0, want: []int{}},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			assert.Equal(t, tt.want, window(items, tt.offset, tt.limit))
		})
	}
}

// TestConverters covers each keeping every item in order and playable leaving out the tracks
// its converter rejects.
func TestConverters(t *testing.T) {
	t.Parallel()

	double := func(n *int) int { return *n * 2 }
	assert.Equal(t, []int{2, 4, 6}, each([]int{1, 2, 3}, double))
	assert.Empty(t, each([]int(nil), double))

	odd := func(n *int) (sources.Track, bool) {
		return sources.Track{Source: "", Ref: strconv.Itoa(*n), Title: "", Artist: "", Album: "", Year: 0, Duration: 0},
			*n%2 == 1
	}

	tracks := playable([]int{1, 2, 3}, odd)
	require.Len(t, tracks, 2)
	assert.Equal(t, "1", tracks[0].Ref)
	assert.Equal(t, "3", tracks[1].Ref)
	assert.Empty(t, playable([]int(nil), odd))
}
