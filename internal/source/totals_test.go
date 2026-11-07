// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package source

import (
	"context"
	"errors"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/internal/catalog"
)

// countedBrowser is a browser whose albums report their size. When artists is set, its artists
// and tracks do too, as the local files' index does. When err is set, one of its listings fails.
type countedBrowser struct {
	// err fails the listing named failing when set.
	err error
	// failing is the listing err fails: albums, artists or tracks.
	failing string
	// albums, artists and tracks are the sizes the listings report.
	albums, artists, tracks int
}

// albumsOnly is a browser that lists albums alone.
type albumsOnly struct {
	// albums is the size the listing reports.
	albums int
}

// errCount fails a count in the tests.
var errCount = errors.New("index locked")

// The counted browser lists albums, artists and tracks.
var (
	_ ArtistBrowser = (*countedBrowser)(nil)
	_ TrackBrowser  = (*countedBrowser)(nil)
)

// Albums reports the album count.
func (b *countedBrowser) Albums(context.Context, catalog.AlbumQuery) (catalog.Page[catalog.Album], error) {
	return catalog.Page[catalog.Album]{Items: nil, Total: b.albums}, b.fails("albums")
}

// AlbumTracks lists nothing.
func (*countedBrowser) AlbumTracks(context.Context, string) ([]catalog.Track, error) {
	return nil, nil
}

// Artists reports the artist count.
func (b *countedBrowser) Artists(context.Context, catalog.ListQuery) (catalog.Page[catalog.Artist], error) {
	return catalog.Page[catalog.Artist]{Items: nil, Total: b.artists}, b.fails("artists")
}

// Tracks reports the track count.
func (b *countedBrowser) Tracks(context.Context, catalog.ListQuery) (catalog.Page[catalog.Track], error) {
	return catalog.Page[catalog.Track]{Items: nil, Total: b.tracks}, b.fails("tracks")
}

// fails returns err for the listing that fails.
func (b *countedBrowser) fails(listing string) error {
	if listing == b.failing {
		return b.err
	}

	return nil
}

// Albums reports the album count.
func (b albumsOnly) Albums(context.Context, catalog.AlbumQuery) (catalog.Page[catalog.Album], error) {
	return catalog.Page[catalog.Album]{Items: nil, Total: b.albums}, nil
}

// AlbumTracks lists nothing.
func (albumsOnly) AlbumTracks(context.Context, string) ([]catalog.Track, error) {
	return nil, nil
}

// counted returns a connection whose browser, artist and track listings are browser's, as the
// local files' connection is.
//
// Parameters:
//   - browser: the browser.
//
// Returns:
//   - *Connection: the connection.
func counted(browser *countedBrowser) *Connection {
	return &Connection{Browser: browser, Artists: browser, Tracks: browser}
}

// TestCountListings covers counting a source:
//   - each listing's size.
//   - a listing that reports no size.
//   - a source that lists albums alone.
//   - a source whose browser could list artists and tracks, but whose connection declares no
//     such listing, which counts none.
//   - a failure naming what it counted.
func TestCountListings(t *testing.T) {
	t.Parallel()

	totals, err := CountListings(t.Context(), counted(&countedBrowser{err: nil, failing: "", albums: 1046, artists: 336, tracks: 8412}))
	require.NoError(t, err)
	assert.Equal(t, Totals{Albums: 1046, Artists: 336, Tracks: 8412}, totals)

	totals, err = CountListings(t.Context(), counted(&countedBrowser{err: nil, failing: "", albums: 12, artists: 3, tracks: catalog.TotalUnknown}))
	require.NoError(t, err)
	assert.Equal(t, Totals{Albums: 12, Artists: 3, Tracks: catalog.TotalUnknown}, totals)

	totals, err = CountListings(t.Context(), &Connection{Browser: albumsOnly{albums: 2}})
	require.NoError(t, err)
	assert.Equal(t, Totals{Albums: 2, Artists: catalog.TotalUnknown, Tracks: catalog.TotalUnknown}, totals)

	undeclared := &Connection{Browser: &countedBrowser{err: nil, failing: "", albums: 5, artists: 3, tracks: 9}}
	totals, err = CountListings(t.Context(), undeclared)
	require.NoError(t, err)
	assert.Equal(t, Totals{Albums: 5, Artists: catalog.TotalUnknown, Tracks: catalog.TotalUnknown}, totals)

	for _, listing := range []string{"albums", "artists", "tracks"} {
		_, err = CountListings(t.Context(), counted(&countedBrowser{err: errCount, failing: listing, albums: 1, artists: 1, tracks: 1}))
		require.ErrorIs(t, err, errCount)
		assert.ErrorContains(t, err, "count "+listing)
	}
}
