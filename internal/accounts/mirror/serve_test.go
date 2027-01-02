// Copyright (c) Nicholas Fedor 2027 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package mirror

import (
	"context"
	"fmt"
	"slices"
	"testing"
	"time"

	"github.com/rs/zerolog"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/internal/catalog"
	"github.com/nicholas-fedor/gofi/internal/source"
)

// live is the listings of a server as the server answers them itself, with each row titled live.
// That lets a test tell the server's answer from a copy's.
type live struct {
	// asked counts the listings asked of the server.
	asked int
}

// liveTitle titles every row the server answers itself.
const liveTitle = "live"

// The server implements the browser and both listings.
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

// shelf is a server that lists the albums of one genre in the orders every server lists in, a page
// at a time, and refuses every other order.
type shelf struct {
	// albums are the genre's albums, in name order.
	albums []catalog.Album
	// asked counts the pages asked of the server.
	asked int
}

// The shelf serves as a browser.
var _ source.Browser = (*shelf)(nil)

// AlbumTracks returns no track.
//
// Returns:
//   - []catalog.Track: nil.
//   - error: always nil.
func (s *shelf) AlbumTracks(context.Context, string) ([]catalog.Track, error) {
	return nil, nil
}

// Albums returns one page of the genre's albums by name.
//
// Parameters:
//   - query: the page.
//
// Returns:
//   - catalog.Page[catalog.Album]: the page, with the genre's album count.
//   - error: [catalog.ErrUnsupportedSort] for an order servers do not list in.
func (s *shelf) Albums(_ context.Context, query catalog.AlbumQuery) (catalog.Page[catalog.Album], error) {
	if !slices.Contains(catalog.AlbumSorts(), query.Sort) {
		return catalog.Page[catalog.Album]{}, fmt.Errorf("%w: %s", catalog.ErrUnsupportedSort, query.Sort)
	}

	s.asked++

	return catalog.Page[catalog.Album]{Items: paged(s.albums, query.Offset, query.Limit), Total: len(s.albums)}, nil
}

// TestServeSortsNarrowed covers the albums of a genre in an order the server does not list them in,
// which a copied server's menu offers:
//   - while the mirror has no copy, the listing fails, since no such order is offered yet.
//   - with a copy, gofi reads the genre's albums from the server and sorts them itself, either way.
//   - the pages that follow, and the same listing asked again, cost no request.
//   - a new copy of the albums reads them from the server again, and so does a check that finds the copy current.
//   - an order the server lists in is still the server's own answer.
func TestServeSortsNarrowed(t *testing.T) {
	t.Parallel()

	s, _ := newStore(t)
	log := zerolog.Nop()
	keeper := NewKeeper(s, &log)
	lib := newLibrary(1, "scan-1")
	server0 := &shelf{asked: 0, albums: []catalog.Album{
		{Ref: "j1", Title: "Blue Train", Tracks: 5, Duration: 42 * time.Minute, Genre: "Jazz"},
		{Ref: "j2", Title: "Giant Steps", Tracks: 7, Duration: 37 * time.Minute, Genre: "Jazz"},
		{Ref: "j3", Title: "Kind of Blue", Tracks: 5, Duration: 46 * time.Minute, Genre: "Jazz"},
		{Ref: "j4", Title: "Untimed", Tracks: 9, Duration: 0, Genre: "Jazz"},
	}}
	ctx := t.Context()

	conn := keeper.Serve(&source.Connection{Key: server, Browser: server0, Mirror: lib})
	longest := catalog.AlbumQuery{Genre: "Jazz", Offset: 0, Limit: 2, Sort: catalog.SortLength}

	_, err := conn.Browser.Albums(ctx, longest)
	require.ErrorIs(t, err, ErrNoCopy)
	assert.Zero(t, server0.asked)

	_, err = s.Sync(ctx, source.Origin{Key: server}, lib)
	require.NoError(t, err)

	page, err := conn.Browser.Albums(ctx, longest)
	require.NoError(t, err)
	assert.Equal(t, 4, page.Total)
	assert.Equal(t, []string{"Kind of Blue", "Blue Train"}, titles(page.Items))
	assert.Equal(t, 1, server0.asked, "the genre's albums are read in one page")

	longest.Offset = 2
	page, err = conn.Browser.Albums(ctx, longest)
	require.NoError(t, err)
	assert.Equal(t, []string{"Giant Steps", "Untimed"}, titles(page.Items), "an album of no known length comes last")

	shortest := catalog.AlbumQuery{Genre: "Jazz", Offset: 0, Limit: 4, Sort: catalog.SortLength, Reversed: true}
	page, err = conn.Browser.Albums(ctx, shortest)
	require.NoError(t, err)
	assert.Equal(t, []string{"Giant Steps", "Blue Train", "Kind of Blue", "Untimed"}, titles(page.Items))
	assert.Equal(t, 2, server0.asked, "another order reads the genre again, and its pages do not")

	fewest := catalog.AlbumQuery{Genre: "Jazz", Offset: 0, Limit: 1, Sort: catalog.SortTracks, Reversed: true}
	page, err = conn.Browser.Albums(ctx, fewest)
	require.NoError(t, err)
	assert.Equal(t, []string{"Blue Train"}, titles(page.Items), "ties fall to the title")

	require.NoError(t, s.Resync(ctx, source.Origin{Key: server}, lib))

	before := server0.asked
	_, err = conn.Browser.Albums(ctx, fewest)
	require.NoError(t, err)
	assert.Equal(t, before+1, server0.asked, "a new copy of the albums reads the genre from the server again")

	lib.marker = ""
	s.now = func() time.Time { return time.Now().Add(interval) }

	changed, err := s.Sync(ctx, source.Origin{Key: server}, lib)
	require.NoError(t, err)
	assert.False(t, changed)

	_, err = conn.Browser.Albums(ctx, fewest)
	require.NoError(t, err)
	assert.Equal(t, before+2, server0.asked, "the server is asked again though its albums are as they were")

	byName := catalog.AlbumQuery{Genre: "Jazz", Offset: 0, Limit: 4, Sort: catalog.SortName}
	_, err = conn.Browser.Albums(ctx, byName)
	require.NoError(t, err)
	assert.Equal(t, before+3, server0.asked, "the server lists the genre in its own orders itself")

	_, err = conn.Browser.Albums(ctx, catalog.AlbumQuery{Offset: 0, Limit: 4, Sort: catalog.AlbumSort(99)})
	require.ErrorIs(t, err, catalog.ErrUnsupportedSort, "a value that names no order")
}

// titles returns the titles of albums, in order.
//
// Parameters:
//   - albums: the albums.
//
// Returns:
//   - []string: the titles.
func titles(albums []catalog.Album) []string {
	listed := make([]string, 0, len(albums))

	for i := range albums {
		listed = append(listed, albums[i].Title)
	}

	return listed
}

// TestServe covers a server's connection answered from the mirror:
//   - until a copy is whole, every listing is the server's own.
//   - then the albums, an album artist's albums, the artists, and the tracks come from the copies.
//   - the server still answers what the copies cannot. That is a genre, a decade, an artist without
//     an album filed under it, an order the copies do not keep, and the tracks of an album.
//   - its pages load as a scrollbar moves, and its Refresh runs the connection's own and asks for
//     a new copy.
func TestServe(t *testing.T) {
	t.Parallel()

	s, _ := newStore(t)
	log := zerolog.Nop()
	keeper := NewKeeper(s, &log)
	server0, lib, refreshed := &live{asked: 0}, newLibrary(3, "scan-1"), 0

	conn := keeper.Serve(&source.Connection{
		Key: server, Browser: server0, Artists: server0, Tracks: server0, Mirror: lib,
		Paging:  catalog.Paging{Rows: 500, Local: false},
		Refresh: func() { refreshed++ },
	})
	ctx := t.Context()

	assert.Equal(t, catalog.Paging{Rows: 500, Local: true}, conn.Paging)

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

	_, err = s.Sync(ctx, source.Origin{Key: server}, lib)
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

	asked := server0.asked

	tracks, err = conn.Tracks.Tracks(ctx, catalog.TrackQuery{Offset: 0, Limit: 5, Sort: catalog.TrackAdded})
	require.NoError(t, err)
	assert.Equal(t, 36, tracks.Total)
	assert.Equal(t, asked, server0.asked, "the copy lists the tracks by when the server added them")

	ofAlbum, err := conn.Browser.AlbumTracks(ctx, "al-00")
	require.NoError(t, err)
	assert.Equal(t, liveTitle, ofAlbum[0].Title, "an album's tracks carry what the server alone says of them")

	conn.Refresh()
	assert.Equal(t, 1, refreshed)
	assert.Contains(t, keeper.takeAsked(), server, "a refresh asks for a new copy")
}

// TestServeStatus covers the status of a server gofi copies. The copies leave a server that is down offline.
// The next call that copies its listings connects it again.
func TestServeStatus(t *testing.T) {
	t.Parallel()

	s, _ := newStore(t)
	log := zerolog.Nop()
	server0, lib := &live{asked: 0}, newLibrary(3, "scan-1")
	monitored := source.Monitored(&source.Connection{Key: server, Browser: server0, Mirror: lib})
	conn := NewKeeper(s, &log).Serve(&monitored)

	_, err := s.Sync(t.Context(), source.Origin{Key: server}, conn.Mirror)
	require.NoError(t, err)
	assert.Equal(t, source.StatusConnected, conn.ServiceStatus())

	lib.set(func(l *library) { l.markerErr = errDown })

	_, err = s.Sync(t.Context(), source.Origin{Key: server}, conn.Mirror)
	require.ErrorIs(t, err, errDown)

	_, err = conn.Browser.Albums(t.Context(), catalog.AlbumQuery{Offset: 0, Limit: 5, Sort: catalog.SortName})
	require.NoError(t, err)
	assert.Zero(t, server0.asked, "the copy lists the albums")
	assert.Equal(t, source.StatusOffline, conn.ServiceStatus())

	lib.set(func(l *library) { l.markerErr = nil })

	_, err = s.Sync(t.Context(), source.Origin{Key: server}, conn.Mirror)
	require.NoError(t, err)
	assert.Equal(t, source.StatusConnected, conn.ServiceStatus())
}

// TestServeLeaves covers what the mirror leaves as it is. A connection with no server to copy
// keeps its listings and its paging. A served connection that lacks the artist listing and the
// track listing does not gain them.
func TestServeLeaves(t *testing.T) {
	t.Parallel()

	s, _ := newStore(t)
	log := zerolog.Nop()
	keeper := NewKeeper(s, &log)
	server0 := &live{asked: 0}

	plain := source.Connection{Key: server, Browser: server0, Paging: catalog.Paging{Rows: 100, Local: false}}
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
