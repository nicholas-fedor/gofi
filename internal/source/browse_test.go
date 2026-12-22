// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package source

import (
	"context"
	"errors"
	"strconv"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/internal/catalog"
)

// artistBrowser lists an artist's albums from memory, a page at a time, and every album's tracks,
// and records the album queries it is asked. It fails the albums or the tracks when asked to.
type artistBrowser struct {
	// albumsErr fails every Albums call when set.
	albumsErr error
	// albums are the artist's albums.
	albums []catalog.Album
	// queries records the album queries, in order.
	queries []catalog.AlbumQuery
	// total is the total each page reports.
	total int
}

// The fake implements a source's browser.
var _ Browser = (*artistBrowser)(nil)

// errAlbumRefused is the failure the artist browser reports when a test sets it.
var errAlbumRefused = errors.New("refused")

// Albums records the query and returns its page of the albums.
//
// Parameters:
//   - q: the page asked for.
//
// Returns:
//   - catalog.Page[catalog.Album]: the page, with the browser's total.
//   - error: albumsErr.
func (b *artistBrowser) Albums(_ context.Context, q catalog.AlbumQuery) (catalog.Page[catalog.Album], error) {
	b.queries = append(b.queries, q)

	if b.albumsErr != nil {
		return catalog.Page[catalog.Album]{}, b.albumsErr
	}

	start := min(q.Offset, len(b.albums))
	end := min(start+q.Limit, len(b.albums))

	return catalog.Page[catalog.Album]{Items: b.albums[start:end], Total: b.total}, nil
}

// AlbumTracks returns one track titled after the album.
//
// Parameters:
//   - album: the album's Ref.
//
// Returns:
//   - []catalog.Track: the track.
//   - error: always nil.
func (b *artistBrowser) AlbumTracks(_ context.Context, album string) ([]catalog.Track, error) {
	return []catalog.Track{{Source: LocalKey, Ref: album + "/1", Title: album}}, nil
}

// TestArtistAlbums covers listing every album of an artist across pages in the order asked for,
// stopping at a short page or at the total, and failing when the albums cannot be listed.
func TestArtistAlbums(t *testing.T) {
	t.Parallel()

	ctx := t.Context()
	albums := make([]catalog.Album, 0, albumPage+1)

	for i := range albumPage + 1 {
		albums = append(albums, catalog.Album{Source: LocalKey, Ref: "album-" + strconv.Itoa(i)})
	}

	many := &artistBrowser{albums: albums, total: catalog.TotalUnknown}

	listed, err := ArtistAlbums(ctx, many, "many", catalog.SortYear)
	require.NoError(t, err)
	assert.Equal(t, albums, listed)
	assert.Len(t, many.queries, 2, "a short page ends the listing")
	assert.Equal(t, catalog.AlbumQuery{Artist: "many", Offset: albumPage, Limit: albumPage, Sort: catalog.SortYear},
		many.queries[1])

	exact := &artistBrowser{albums: albums[:albumPage], total: albumPage}

	listed, err = ArtistAlbums(ctx, exact, "exact", catalog.SortName)
	require.NoError(t, err)
	assert.Len(t, listed, albumPage)
	assert.Len(t, exact.queries, 1, "a full last page ends at the total")
	assert.Equal(t, catalog.SortName, exact.queries[0].Sort, "the albums list in the order asked for")

	_, err = ArtistAlbums(ctx, &artistBrowser{albumsErr: errAlbumRefused}, "many", catalog.SortYear)
	require.ErrorIs(t, err, errAlbumRefused)
	assert.ErrorContains(t, err, "load albums")
}

// countedBrowser is a browser whose albums report their size, and its artists and tracks too when
// artists is set. When err is set, one of its listings fails.
type countedBrowser struct {
	// err fails the listing named failing when set.
	err error
	// failing is the listing err fails, which is albums, artists, or tracks.
	failing string
	// albums, artists, and tracks are the sizes the listings report.
	albums, artists, tracks int
}

// albumsOnly is a browser that lists albums alone.
type albumsOnly struct {
	// albums is the size the listing reports.
	albums int
}

// errCount fails a count in the tests.
var errCount = errors.New("index locked")

// The counted browser lists albums, artists, and tracks.
var (
	_ ArtistBrowser = (*countedBrowser)(nil)
	_ TrackBrowser  = (*countedBrowser)(nil)
)

// Albums reports the album count.
//
// Returns:
//   - catalog.Page[catalog.Album]: a page of no albums with the total.
//   - error: the failure when albums is the failing listing.
func (b *countedBrowser) Albums(context.Context, catalog.AlbumQuery) (catalog.Page[catalog.Album], error) {
	return catalog.Page[catalog.Album]{Items: nil, Total: b.albums}, b.fails("albums")
}

// AlbumTracks lists nothing.
//
// Returns:
//   - []catalog.Track: always nil.
//   - error: always nil.
func (*countedBrowser) AlbumTracks(context.Context, string) ([]catalog.Track, error) {
	return nil, nil
}

// Artists reports the artist count.
//
// Returns:
//   - catalog.Page[catalog.Artist]: a page of no artists with the total.
//   - error: the failure when artists is the failing listing.
func (b *countedBrowser) Artists(context.Context, catalog.ArtistQuery) (catalog.Page[catalog.Artist], error) {
	return catalog.Page[catalog.Artist]{Items: nil, Total: b.artists}, b.fails("artists")
}

// Tracks reports the track count.
//
// Returns:
//   - catalog.Page[catalog.Track]: a page of no tracks with the total.
//   - error: the failure when tracks is the failing listing.
func (b *countedBrowser) Tracks(context.Context, catalog.TrackQuery) (catalog.Page[catalog.Track], error) {
	return catalog.Page[catalog.Track]{Items: nil, Total: b.tracks}, b.fails("tracks")
}

// fails returns err for the listing that fails.
//
// Parameters:
//   - listing: the listing's name.
//
// Returns:
//   - error: the failure, or nil for any other listing.
func (b *countedBrowser) fails(listing string) error {
	if listing == b.failing {
		return b.err
	}

	return nil
}

// Albums reports the album count.
//
// Returns:
//   - catalog.Page[catalog.Album]: a page of no albums with the total.
//   - error: always nil.
func (b albumsOnly) Albums(context.Context, catalog.AlbumQuery) (catalog.Page[catalog.Album], error) {
	return catalog.Page[catalog.Album]{Items: nil, Total: b.albums}, nil
}

// AlbumTracks lists nothing.
//
// Returns:
//   - []catalog.Track: always nil.
//   - error: always nil.
func (albumsOnly) AlbumTracks(context.Context, string) ([]catalog.Track, error) {
	return nil, nil
}

// counted returns a connection whose browser, artist, and track listings are browser's.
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
//   - a source whose browser could list artists and tracks, but whose connection declares no such
//     listing, which counts none.
//   - a failure that says which listing it was counting.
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
