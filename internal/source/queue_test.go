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

	"github.com/nicholas-fedor/gofi/internal/media"
	"github.com/nicholas-fedor/gofi/internal/playback"
)

// albumBrowser lists one album's tracks from memory and records the albums it is asked for. It
// fails with err when err is set.
type albumBrowser struct {
	// err fails every call when set.
	err error
	// tracks are the album's tracks.
	tracks []media.Track
	// refs records the albums AlbumTracks was asked for, in order.
	refs []string
}

// artistBrowser lists an artist's albums from memory, a page at a time, and every album's tracks.
// It records the album queries it is asked. It fails the albums or the tracks when asked to.
type artistBrowser struct {
	// albumsErr fails every Albums call when set.
	albumsErr error
	// tracksErr fails every AlbumTracks call when set.
	tracksErr error
	// albums are the artist's albums.
	albums []media.Album
	// queries records the album queries, in order.
	queries []media.AlbumQuery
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
func (b *albumBrowser) Albums(context.Context, media.AlbumQuery) (media.Page[media.Album], error) {
	return media.Page[media.Album]{Items: nil, Total: 0}, b.err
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
func (b *albumBrowser) AlbumTracks(_ context.Context, album string) ([]media.Track, error) {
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

	browser := &albumBrowser{err: nil, refs: nil, tracks: []media.Track{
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
//   - media.Page[media.Album]: the page, with the browser's total.
//   - error: albumsErr.
func (b *artistBrowser) Albums(_ context.Context, q media.AlbumQuery) (media.Page[media.Album], error) {
	b.queries = append(b.queries, q)

	if b.albumsErr != nil {
		return media.Page[media.Album]{}, b.albumsErr
	}

	start := min(q.Offset, len(b.albums))
	end := min(start+q.Limit, len(b.albums))

	return media.Page[media.Album]{Items: b.albums[start:end], Total: b.total}, nil
}

// AlbumTracks returns one track titled after the album.
//
// Parameters:
//   - _: unused.
//   - album: the album's Ref.
//
// Returns:
//   - []media.Track: the track.
//   - error: tracksErr.
func (b *artistBrowser) AlbumTracks(_ context.Context, album string) ([]media.Track, error) {
	if b.tracksErr != nil {
		return nil, b.tracksErr
	}

	return []media.Track{{Source: LocalKey, Ref: album + "/1", Title: album}}, nil
}

// TestArtistItems covers loading every track of an artist across pages of albums in the order
// asked for. It covers stopping at a short page or at the total. It also covers failing when the
// albums or an album's tracks cannot be listed.
func TestArtistItems(t *testing.T) {
	t.Parallel()

	ctx := t.Context()
	albums := make([]media.Album, 0, albumPage+1)

	for i := range albumPage + 1 {
		albums = append(albums, media.Album{Source: LocalKey, Ref: "album-" + strconv.Itoa(i)})
	}

	many := &artistBrowser{albums: albums, total: media.TotalUnknown}

	items, err := ArtistItems(ctx, many, "many", media.SortYear)
	require.NoError(t, err)
	assert.Len(t, items, albumPage+1)
	assert.Equal(t, "album-0", items[0].Title)
	assert.Len(t, many.queries, 2, "a short page ends the listing")
	assert.Equal(t, media.SortYear, many.queries[1].Sort)

	exact := &artistBrowser{albums: albums[:albumPage], total: albumPage}

	items, err = ArtistItems(ctx, exact, "exact", media.SortName)
	require.NoError(t, err)
	assert.Len(t, items, albumPage)
	assert.Len(t, exact.queries, 1, "a full last page ends at the total")
	assert.Equal(t, media.SortName, exact.queries[0].Sort, "the albums list in the order asked for")

	_, err = ArtistItems(ctx, &artistBrowser{albumsErr: errAlbumRefused}, "many", media.SortYear)
	require.ErrorIs(t, err, errAlbumRefused)
	require.ErrorContains(t, err, "load albums")

	_, err = ArtistItems(ctx, &artistBrowser{albums: albums, tracksErr: errAlbumRefused}, "many", media.SortYear)
	require.ErrorIs(t, err, errAlbumRefused)
	assert.ErrorContains(t, err, "load album")
}
