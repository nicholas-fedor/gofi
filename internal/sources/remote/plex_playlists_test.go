// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package remote

import (
	"slices"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/internal/secrets"
	"github.com/nicholas-fedor/gofi/internal/sources"
	"github.com/nicholas-fedor/gofi/internal/sources/httpx"
	"github.com/nicholas-fedor/gofi/internal/sources/plex"
	"github.com/nicholas-fedor/gofi/internal/sources/plex/plextest"
)

// TestPlexPlaylists covers the pages of the audio playlists with the entry count and length the
// server gives, a page past the end, and a page refused before any request.
func TestPlexPlaylists(t *testing.T) {
	t.Parallel()

	server, count := plexBrowser(t, [2]int{2, 0})
	full, _ := plextest.Playlist("3")
	empty, _ := plextest.Playlist("4")

	page, err := server.Playlists(t.Context(), sources.ListQuery{Offset: 0, Limit: 1})
	require.NoError(t, err)
	assert.Equal(t, sources.Page[sources.Playlist]{Items: []sources.Playlist{{
		Source: plexKey, Ref: full, Title: "Playlist 3", Owner: "", Count: 5, Duration: 4 * time.Minute,
	}}, Total: 2}, page)

	page, err = server.Playlists(t.Context(), sources.ListQuery{Offset: 1, Limit: 5})
	require.NoError(t, err)
	assert.Equal(t, []sources.Playlist{{Source: plexKey, Ref: empty, Title: "Playlist 4"}}, page.Items)

	page, err = server.Playlists(t.Context(), sources.ListQuery{Offset: 5, Limit: 5})
	require.NoError(t, err)
	assert.Equal(t, sources.Page[sources.Playlist]{Items: []sources.Playlist{}, Total: 2}, page)
	assert.Equal(t, [][2]string{{"0", "1"}, {"1", "5"}, {"5", "5"}}, pageAt(t, count, "/playlists"))

	before := count.total()

	_, err = server.Playlists(t.Context(), sources.ListQuery{Offset: 0, Limit: 0})
	require.ErrorIs(t, err, sources.ErrBadListQuery)
	assert.Equal(t, before, count.total())
}

// TestPlexPlaylistTracks covers a playlist's tracks in playlist order, with the same refs,
// formats and gain data as the albums' tracks, the entry without a file left out, an empty
// playlist, and the refusals: a key that is not a rating key and a playlist the server does not
// have.
func TestPlexPlaylistTracks(t *testing.T) {
	t.Parallel()

	server, _ := plexBrowser(t, [2]int{2, 0})
	full, _ := plextest.Playlist("3")
	empty, _ := plextest.Playlist("4")

	first, err := server.AlbumTracks(t.Context(), "320")
	require.NoError(t, err)
	second, err := server.AlbumTracks(t.Context(), "321")
	require.NoError(t, err)

	want := slices.Concat(first, second)
	slices.Reverse(want)

	tracks, err := server.PlaylistTracks(t.Context(), full)
	require.NoError(t, err)
	assert.Equal(t, want, tracks)
	assert.Equal(t, plexStreamed, tracks[0].Format)
	assert.Equal(t, plexAnalyzedSecond, tracks[0].Gain)

	tracks, err = server.PlaylistTracks(t.Context(), empty)
	require.NoError(t, err)
	assert.Empty(t, tracks)

	_, err = server.PlaylistTracks(t.Context(), "95")
	require.ErrorIs(t, err, plex.ErrNotFound)

	_, err = server.PlaylistTracks(t.Context(), "../93")
	require.ErrorIs(t, err, plex.ErrBadKey)
}

// TestPlexPlaylistTracksPaged covers a playlist longer than one request holds, read in pages of
// plexEntries until its end.
func TestPlexPlaylistTracksPaged(t *testing.T) {
	t.Parallel()

	// 251 albums of two tracks make 502 tracks, and the entry without a file makes 503 entries.
	server, count := plexBrowser(t, [2]int{251, 0})
	full, _ := plextest.Playlist("3")

	tracks, err := server.PlaylistTracks(t.Context(), full)
	require.NoError(t, err)
	assert.Len(t, tracks, 502)
	assert.Equal(t, [][2]string{{"0", "500"}, {"500", "500"}}, pageAt(t, count, "/playlists/"+full+"/items"))
}

// TestPlexPlaylistArt covers a playlist's image: asked for as the playlist's own thumbnail
// before a listing, which the fake has none of, and as the composite the listing named
// afterwards, while an album's thumbnail is unchanged.
func TestPlexPlaylistArt(t *testing.T) {
	t.Parallel()

	server, _ := plexBrowser(t, [2]int{2, 0})
	full, _ := plextest.Playlist("3")
	empty, _ := plextest.Playlist("4")

	checkArt(t, server, []artCase{{album: full, wantErr: sources.ErrNoArt, noArt: true}})

	_, err := server.Playlists(t.Context(), sources.ListQuery{Offset: 0, Limit: 5})
	require.NoError(t, err)

	checkArt(t, server, []artCase{
		{album: full, wantType: "image/png", want: plextest.Thumb(full)},
		{album: empty, wantType: "image/png", want: plextest.Thumb(empty)},
		{album: "320", wantType: "image/png", want: plextest.Thumb("320")},
	})
}

// TestPlexPlaylistsRenewToken covers the server refusing the stored token during a playlist
// listing and while reading a playlist's tracks: gofi looks the server's current token up on
// plex.tv once, keeps it, and both calls carry on.
func TestPlexPlaylistsRenewToken(t *testing.T) {
	t.Parallel()

	fake := plextest.New(t, 0, [2]int{2, 0})
	fake.RefuseTransient()

	_, creds, acct := plexFixture(t, fake)
	ctx := t.Context()

	server, err := Connect(ctx, creds, &acct, httpx.NewClient())
	require.NoError(t, err)

	fake.Expire()

	page, err := listPlaylists(ctx, server, sources.ListQuery{Offset: 0, Limit: 5})
	require.NoError(t, err)
	assert.Len(t, page.Items, 2)

	full, _ := plextest.Playlist("3")

	tracks, err := playlistTracks(ctx, server, full)
	require.NoError(t, err)
	assert.Len(t, tracks, 4)
	assert.Equal(t, 1, fake.Lookups(), "the token is looked up once")

	token, err := creds.Get(ctx, secrets.Item(acct.ID, FieldPlexToken))
	require.NoError(t, err)
	assert.Equal(t, fake.ServerToken(), token.Reveal(), "the new server token is kept")
}
