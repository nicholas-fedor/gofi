// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package source

import (
	"context"
	"errors"
	"strconv"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/internal/catalog"
	"github.com/nicholas-fedor/gofi/internal/playback"
)

// albumBrowser lists one album's tracks from memory and records the albums it is asked for. It
// fails with err when err is set.
type albumBrowser struct {
	// err fails every call when set.
	err error
	// tracks are the album's tracks.
	tracks []catalog.Track
	// refs records the albums AlbumTracks was asked for, in order.
	refs []string
}

// artistBrowser lists an artist's albums from memory, a page at a time, and every album's tracks.
// It records the album queries it is asked. It fails the albums or the tracks when asked to.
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

// The fakes stand in for a source's browser.
var (
	_ Browser = (*albumBrowser)(nil)
	_ Browser = (*artistBrowser)(nil)
)

// errAlbumRefused is the failure the album browser reports when a test sets it.
var errAlbumRefused = errors.New("refused")

// Albums lists no albums.
//
// Parameters:
//   - ctx: unused.
//   - q: unused.
//
// Returns:
//   - Page[Album]: an empty page.
//   - error: err.
func (b *albumBrowser) Albums(context.Context, catalog.AlbumQuery) (catalog.Page[catalog.Album], error) {
	return catalog.Page[catalog.Album]{Items: nil, Total: 0}, b.err
}

// AlbumTracks records album and returns the tracks.
//
// Parameters:
//   - ctx: unused.
//   - album: the album's Ref, which is recorded.
//
// Returns:
//   - []Track: the tracks.
//   - error: err.
func (b *albumBrowser) AlbumTracks(_ context.Context, album string) ([]catalog.Track, error) {
	b.refs = append(b.refs, album)

	if b.err != nil {
		return nil, b.err
	}

	return b.tracks, nil
}

// minSec builds a length from minutes and seconds.
func minSec(minutes, seconds int) time.Duration {
	return time.Duration(minutes)*time.Minute + time.Duration(seconds)*time.Second
}

// TestAlbumItems covers an album's tracks becoming queue items in order, carrying their source
// and ref. It also covers a failure to list them being wrapped.
func TestAlbumItems(t *testing.T) {
	t.Parallel()

	browser := &albumBrowser{err: nil, refs: nil, tracks: []catalog.Track{
		{
			Source: "subsonic:3", Ref: "t1", Title: "Angel", Artist: "Massive Attack", Album: "Mezzanine", Year: 1998,
			Duration: minSec(6, 19),
		},
		{
			Source: "subsonic:3", Ref: "t2", Title: "Risingson", Artist: "Massive Attack", Album: "Mezzanine",
			Year: 1998, Duration: minSec(4, 58),
		},
	}}

	items, err := AlbumItems(t.Context(), browser, "al-1")
	require.NoError(t, err)
	assert.Equal(t, playback.QueueOf(browser.tracks), items)
	assert.Equal(t, 2, items[1].TrackCount, "each item knows how many tracks the album holds")
	assert.Equal(t, []string{"al-1"}, browser.refs)

	browser.err = errAlbumRefused

	_, err = AlbumItems(t.Context(), browser, "al-1")
	require.ErrorIs(t, err, errAlbumRefused)
}

// Albums records the query and returns its page of the albums.
//
// Parameters:
//   - _: unused.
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
//   - _: unused.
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
