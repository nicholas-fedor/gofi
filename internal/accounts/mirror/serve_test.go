// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package mirror

import (
	"context"
	"testing"

	"github.com/rs/zerolog"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/internal/catalog"
	"github.com/nicholas-fedor/gofi/internal/source"
)

// live is the listings of a server as the server answers them itself. Each of its rows is titled
// live, so a test tells the server's answer from a copy's.
type live struct {
	// asked counts the listings asked of the server.
	asked int
}

// liveTitle titles every row the server answers itself.
const liveTitle = "live"

// The server answers the browser and both listings.
var (
	_ source.Browser       = (*live)(nil)
	_ source.ArtistBrowser = (*live)(nil)
	_ source.TrackBrowser  = (*live)(nil)
)

// AlbumTracks returns one track.
//
// Returns:
//   - []catalog.Track: the track.
//   - error: always nil.
func (l *live) AlbumTracks(context.Context, string) ([]catalog.Track, error) {
	l.asked++

	return []catalog.Track{{Title: liveTitle}}, nil
}

// Albums returns one album.
//
// Returns:
//   - catalog.Page[catalog.Album]: the album.
//   - error: always nil.
func (l *live) Albums(context.Context, catalog.AlbumQuery) (catalog.Page[catalog.Album], error) {
	l.asked++

	return catalog.Page[catalog.Album]{Items: []catalog.Album{{Title: liveTitle}}, Total: 1}, nil
}

// Artists returns one artist.
//
// Returns:
//   - catalog.Page[catalog.Artist]: the artist.
//   - error: always nil.
func (l *live) Artists(context.Context, catalog.ArtistQuery) (catalog.Page[catalog.Artist], error) {
	l.asked++

	return catalog.Page[catalog.Artist]{Items: []catalog.Artist{{Name: liveTitle}}, Total: 1}, nil
}

// Tracks returns one track.
//
// Returns:
//   - catalog.Page[catalog.Track]: the track.
//   - error: always nil.
func (l *live) Tracks(context.Context, catalog.TrackQuery) (catalog.Page[catalog.Track], error) {
	l.asked++

	return catalog.Page[catalog.Track]{Items: []catalog.Track{{Title: liveTitle}}, Total: 1}, nil
}

// TestServe covers a server's connection answered from the mirror:
//   - until a copy is whole, every listing is the server's own.
//   - then the albums, an album artist's albums, the artists and the tracks come from the copies.
//   - the server still answers what the copies cannot: a genre, a decade, an artist no album is
//     filed under, an order the copies do not keep, and the tracks of an album.
//   - its pages load as a scrollbar moves and none is asked for ahead, and its Refresh runs the
//     connection's own and asks for a new copy.
func TestServe(t *testing.T) {
	t.Parallel()

	s, _ := newStore(t)
	log := zerolog.Nop()
	keeper := NewKeeper(s, &log)
	server0, lib, refreshed := &live{asked: 0}, newLibrary(3, "scan-1"), 0

	conn := keeper.Serve(&source.Connection{
		Key: server, Browser: server0, Artists: server0, Tracks: server0, Mirror: lib,
		Paging:  catalog.Paging{Rows: 500, Fill: true, Local: false},
		Refresh: func() { refreshed++ },
	})
	ctx := t.Context()

	assert.Equal(t, catalog.Paging{Rows: 500, Fill: false, Local: true}, conn.Paging)

	albums, err := conn.Browser.Albums(ctx, catalog.AlbumQuery{Offset: 0, Limit: 5, Sort: catalog.SortName})
	require.NoError(t, err)
	assert.Equal(t, liveTitle, albums.Items[0].Title, "the server answers until a copy is whole")

	artists, err := conn.Artists.Artists(ctx, catalog.ArtistQuery{Offset: 0, Limit: 5})
	require.NoError(t, err)
	assert.Equal(t, liveTitle, artists.Items[0].Name)

	tracks, err := conn.Tracks.Tracks(ctx, catalog.TrackQuery{Offset: 0, Limit: 5})
	require.NoError(t, err)
	assert.Equal(t, liveTitle, tracks.Items[0].Title)
	assert.Equal(t, 3, server0.asked)

	_, err = s.Sync(ctx, server, lib)
	require.NoError(t, err)

	albums, err = conn.Browser.Albums(ctx, catalog.AlbumQuery{Offset: 0, Limit: 5, Sort: catalog.SortName})
	require.NoError(t, err)
	assert.Equal(t, 12, albums.Total)
	assert.Equal(t, "Album 00", albums.Items[0].Title)

	ofArtist, err := conn.Browser.Albums(ctx, catalog.AlbumQuery{Artist: "ar-2", Offset: 0, Limit: 5, Sort: catalog.SortName})
	require.NoError(t, err)
	assert.Equal(t, 4, ofArtist.Total)

	artists, err = conn.Artists.Artists(ctx, catalog.ArtistQuery{Offset: 0, Limit: 5})
	require.NoError(t, err)
	assert.Equal(t, 3, artists.Total)

	tracks, err = conn.Tracks.Tracks(ctx, catalog.TrackQuery{Offset: 0, Limit: 5})
	require.NoError(t, err)
	assert.Equal(t, 36, tracks.Total)
	assert.Equal(t, 3, server0.asked, "the copies answer without the server")

	for name, query := range map[string]catalog.AlbumQuery{
		"a genre":                        {Genre: "Jazz", Offset: 0, Limit: 5, Sort: catalog.SortName},
		"a decade":                       {Decade: 1990, Offset: 0, Limit: 5, Sort: catalog.SortName},
		"an artist no album is filed to": {Artist: "ar-guest", Offset: 0, Limit: 5, Sort: catalog.SortName},
		"an order the copy lacks":        {Offset: 0, Limit: 5, Sort: catalog.SortRandom},
	} {
		albums, err = conn.Browser.Albums(ctx, query)
		require.NoError(t, err, name)
		assert.Equal(t, liveTitle, albums.Items[0].Title, name)
	}

	tracks, err = conn.Tracks.Tracks(ctx, catalog.TrackQuery{Offset: 0, Limit: 5, Sort: catalog.TrackAdded})
	require.NoError(t, err)
	assert.Equal(t, liveTitle, tracks.Items[0].Title)

	ofAlbum, err := conn.Browser.AlbumTracks(ctx, "al-00")
	require.NoError(t, err)
	assert.Equal(t, liveTitle, ofAlbum[0].Title, "an album's tracks carry what the server alone says of them")

	conn.Refresh()
	assert.Equal(t, 1, refreshed)
	assert.Contains(t, keeper.takeAsked(), server, "a refresh asks for a new copy")
}

// TestServeLeaves covers the connections the mirror leaves as they are: one that names no server
// to copy keeps its listings and its paging, and one without an artist or a track listing gains
// none.
func TestServeLeaves(t *testing.T) {
	t.Parallel()

	s, _ := newStore(t)
	log := zerolog.Nop()
	keeper := NewKeeper(s, &log)
	server0 := &live{asked: 0}

	plain := source.Connection{Key: server, Browser: server0, Paging: catalog.Paging{Rows: 100, Fill: true, Local: false}}
	left := keeper.Serve(&plain)

	assert.Same(t, server0, left.Browser)
	assert.Equal(t, plain.Paging, left.Paging)
	assert.Nil(t, left.Refresh)

	albumsOnly := keeper.Serve(&source.Connection{Key: server, Browser: server0, Mirror: newLibrary(1, "scan-1")})

	assert.NotSame(t, server0, albumsOnly.Browser)
	assert.Nil(t, albumsOnly.Artists)
	assert.Nil(t, albumsOnly.Tracks)

	albumsOnly.Refresh()
	assert.Contains(t, keeper.takeAsked(), server)
}
