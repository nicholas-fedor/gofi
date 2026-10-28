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

// TestArtistsAsk covers the pagers of the artists and of an artist's albums, each asking for the
// page it is given in its order, and the command asking for the picked album's tracks with the
// pick it was asked for, each failure wrapped to say what failed.
func TestArtistsAsk(t *testing.T) {
	t.Parallel()

	s, _, files := artistsBoardState(t)

	artists, err := artistPager(files)(t.Context(), paging.DefaultPageSize, paging.DefaultPageSize)
	require.NoError(t, err)
	assert.Equal(t, "Artist 100", artists.Items[0].Name)
	assert.Equal(t, media.ListQuery{Offset: paging.DefaultPageSize, Limit: paging.DefaultPageSize},
		files.ArtistQueries[len(files.ArtistQueries)-1])
	assert.Nil(t, artistPager(nil), "a source that cannot list its artists has no pager")

	albums, err := albumPager(files, "artist-14", media.SortYear)(t.Context(), 0, paging.DefaultPageSize)
	require.NoError(t, err)
	assert.Len(t, albums.Items, 5)
	assert.Equal(t, media.AlbumQuery{Artist: "artist-14", Offset: 0, Limit: paging.DefaultPageSize, Sort: media.SortYear},
		files.AlbumQueries[len(files.AlbumQueries)-1])

	tracks, ok := s.askTracks()().(tracksMsg)
	require.True(t, ok)
	assert.Len(t, tracks.tracks, 11)
	assert.Equal(t, s.album.seq, tracks.seq)

	files.Err = errWindowLoad

	_, err = artistPager(files)(t.Context(), 0, paging.DefaultPageSize)
	require.ErrorIs(t, err, errWindowLoad)
	require.ErrorContains(t, err, "load artists")

	_, err = albumPager(files, "artist-14", media.SortYear)(t.Context(), 0, paging.DefaultPageSize)
	require.ErrorContains(t, err, "load albums")

	tracks, _ = s.askTracks()().(tracksMsg)
	assert.ErrorContains(t, tracks.err, "load tracks")
}

// TestArtistsAlbumOrder covers the Albums column asking for an artist's albums in the order the
// sort menu keeps for one artist's albums when the artist is picked: year by default, and an
// order chosen in its place for the next pick.
func TestArtistsAlbumOrder(t *testing.T) {
	t.Parallel()

	s, _, files := artistsBoardState(t)
	lastSort := func() media.AlbumSort { return files.AlbumQueries[len(files.AlbumQueries)-1].Sort }

	assert.Equal(t, media.SortYear, lastSort())

	s.deps.Order = func() media.AlbumSort { return media.SortName }

	pressArtists(t, s, "left", "j")
	assert.Equal(t, media.SortName, lastSort(), "the next pick asks in the order chosen")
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
