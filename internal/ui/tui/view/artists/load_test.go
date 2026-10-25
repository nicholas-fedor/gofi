// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package artists

import (
	"context"
	"strconv"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/internal/media"
	"github.com/nicholas-fedor/gofi/internal/sources"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/designtest"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/paging"
)

// tracksFailBrowser is a browser whose albums list but whose tracks never do, as a source that
// goes away between the two calls would.
type tracksFailBrowser struct {
	*designtest.ArtistsBrowser
}

// AlbumTracks fails.
//
// Parameters:
//   - ctx: the context, unused.
//   - album: the album's ref, unused.
//
// Returns:
//   - []media.Track: nil.
//   - error: errWindowLoad.
func (b *tracksFailBrowser) AlbumTracks(_ context.Context, _ string) ([]media.Track, error) {
	return nil, errWindowLoad
}

// TestArtistsAsk covers the commands asking for a page of artists, a page of the picked
// artist's albums in the order of an artist's albums, and the picked album's tracks, each
// delivering what it was asked with the generation, source, index and pick it was asked for, or
// the wrapped error.
func TestArtistsAsk(t *testing.T) {
	t.Parallel()

	s, _, files := artistsBoardState(t)

	page, ok := s.askArtists(t.Context(), 1)().(pageMsg)
	require.True(t, ok)
	require.NoError(t, page.err)
	assert.Equal(t, "Artist 100", page.page.Items[0].Name)
	assert.Equal(t, pageMsg{err: nil, key: sources.LocalKey, page: page.page, index: 1, gen: s.gen}, page)
	assert.Equal(t, media.ListQuery{Offset: paging.DefaultPageSize, Limit: paging.DefaultPageSize}, files.ArtistQueries[1])

	albums, ok := s.askAlbums(0)().(albumsMsg)
	require.True(t, ok)
	assert.Len(t, albums.page.Items, 5)
	assert.Equal(t, s.artist.seq, albums.seq)
	assert.Equal(t, media.AlbumQuery{Artist: "artist-14", Offset: 0, Limit: paging.DefaultPageSize, Sort: media.SortYear},
		files.AlbumQueries[len(files.AlbumQueries)-1], "an artist's albums list by year, as the Albums tab lists them")

	tracks, ok := s.askTracks()().(tracksMsg)
	require.True(t, ok)
	assert.Len(t, tracks.tracks, 11)
	assert.Equal(t, s.album.seq, tracks.seq)

	files.Err = errWindowLoad

	page, _ = s.askArtists(t.Context(), 0)().(pageMsg)
	require.ErrorIs(t, page.err, errWindowLoad)
	require.ErrorContains(t, page.err, "load artists")

	albums, _ = s.askAlbums(0)().(albumsMsg)
	require.ErrorContains(t, albums.err, "load albums")

	tracks, _ = s.askTracks()().(tracksMsg)
	assert.ErrorContains(t, tracks.err, "load tracks")
}

// TestArtistsAlbumOrder covers the Albums column asking for an artist's albums in the order the
// sort menu keeps for one artist's albums, which the model shares with the view: year by
// default, an order chosen in its place, and recently added for an order the source does not
// offer.
func TestArtistsAlbumOrder(t *testing.T) {
	t.Parallel()

	s, _, files := artistsBoardState(t)
	asked := func() media.AlbumSort {
		s.askAlbums(0)()

		return files.AlbumQueries[len(files.AlbumQueries)-1].Sort
	}

	assert.Equal(t, media.SortYear, asked())

	order := media.SortName
	s.deps.Order = func() media.AlbumSort { return order }
	assert.Equal(t, media.SortName, asked())

	order = media.SortAdded
	assert.Equal(t, media.SortAdded, asked(), "the order is read at every ask")
}

// TestArtistsAskCanceled covers the requests for a pick running under the pick's context, so a
// new pick cancels the requests of the one before it.
func TestArtistsAskCanceled(t *testing.T) {
	t.Parallel()

	s, _, _ := artistsBoardState(t)
	ask := s.askTracks()

	s.album.drop()

	tracks, ok := ask().(tracksMsg)
	require.True(t, ok)
	assert.ErrorIs(t, tracks.err, context.Canceled)
}

// TestArtistsAllItems covers loading every track of an artist across pages of albums in the order
// asked for, stopping at a short page or at the total, and failing when an album or its tracks
// cannot be listed.
func TestArtistsAllItems(t *testing.T) {
	t.Parallel()

	files := designtest.ArtistsBoard()
	mezzanine := files.AlbumLists["artist-14"][designtest.ArtistsAlbumRow]

	albums := make([]media.Album, 0, paging.DefaultPageSize+1)
	for i := range paging.DefaultPageSize + 1 {
		album := mezzanine
		album.Ref = "copy-" + strconv.Itoa(i)
		albums = append(albums, album)
		files.TrackLists[album.Ref] = designtest.MezzanineTracks()[:1]
	}

	files.AlbumLists["many"] = albums
	files.AlbumLists["exact"] = albums[:paging.DefaultPageSize]

	items, err := allItems(t.Context(), files, "many", media.SortYear)
	require.NoError(t, err)
	assert.Len(t, items, paging.DefaultPageSize+1)
	assert.Equal(t, "Angel", items[0].Title)

	assert.Equal(t, media.SortYear, files.AlbumQueries[len(files.AlbumQueries)-1].Sort)

	before := len(files.AlbumQueries)
	items, err = allItems(t.Context(), files, "exact", media.SortName)
	require.NoError(t, err)
	assert.Len(t, items, paging.DefaultPageSize)
	assert.Len(t, files.AlbumQueries, before+1, "a full last page ends at the total")
	assert.Equal(t, media.SortName, files.AlbumQueries[before].Sort, "the albums list in the order asked for")

	files.Err = errWindowLoad

	_, err = allItems(t.Context(), files, "many", media.SortYear)
	require.ErrorIs(t, err, errWindowLoad)
	require.ErrorContains(t, err, "load albums")

	files.Err = nil

	_, err = allItems(t.Context(), &tracksFailBrowser{ArtistsBrowser: files}, "many", media.SortYear)
	require.ErrorIs(t, err, errWindowLoad)
	assert.ErrorContains(t, err, "load album")
}
