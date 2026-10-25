// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package albums

import (
	"context"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/internal/media"
	"github.com/nicholas-fedor/gofi/internal/sources"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/designtest"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/paging"
)

// TestAskAlbums covers the command asking for one page at its offset under the context it is
// given, and delivering the page with its generation, source and index, or the wrapped error.
func TestAskAlbums(t *testing.T) {
	t.Parallel()

	files := &designtest.AlbumsBrowser{Listing: designtest.AlbumListing(sources.LocalKey, 250), Total: 250}
	third := media.AlbumQuery{Artist: "", Offset: 200, Limit: 100, Sort: media.SortAdded}

	msg, ok := askAlbums(t.Context(), 7, files, sources.LocalKey, 2, third)().(pageMsg)
	require.True(t, ok)
	require.NoError(t, msg.err)
	assert.Equal(t, uint64(7), msg.gen)
	assert.Equal(t, sources.LocalKey, msg.key)
	assert.Equal(t, 2, msg.index)
	assert.Len(t, msg.page.Items, 50, "the last page is short")
	assert.Equal(t, []media.AlbumQuery{third}, files.Queries)

	files.Err = errRefused

	msg, ok = askAlbums(t.Context(), 7, files, sources.LocalKey, 0, media.AlbumQuery{Offset: 0, Limit: 100})().(pageMsg)
	require.True(t, ok)
	require.ErrorIs(t, msg.err, errRefused)
}

// TestLoad covers the pages around the cursor asked for under the source set's generation, in the
// order in use, for the list's rows or the grid's cards, and nothing once they are asked for or
// while there is no source.
func TestLoad(t *testing.T) {
	t.Parallel()

	files := &designtest.AlbumsBrowser{Listing: designtest.BoardAlbums(), Total: designtest.AlbumsCount}
	s, lineup := newState(t, files, nil)

	ctx, cancel := context.WithCancel(t.Context())
	cancel()

	lineup.ctx = ctx //nolint:fatcontext // The generation runs under a context the test ended.

	settle(t, s, s.Load())

	require.Len(t, files.Queries, 1)
	assert.Equal(t, media.AlbumQuery{Artist: "", Offset: 0, Limit: paging.DefaultPageSize, Sort: media.SortAdded},
		files.Queries[0])
	require.ErrorIs(t, lineup.reports[0].err, context.Canceled, "the request runs under the generation's context")

	lineup.ctx = t.Context()
	s.Show()
	settle(t, s, s.Load())
	assert.Nil(t, s.Load(), "the pages around the cursor have loaded")

	s.list.Cursor = 140
	s.grid.on, s.grid.size = true, gridSize{cols: 7, rows: 3}

	before := len(files.Queries)
	settle(t, s, s.Load())

	offsets := make([]int, 0, len(files.Queries))
	for _, query := range files.Queries[before:] {
		offsets = append(offsets, query.Offset)
	}

	assert.Equal(t, []int{100, 200}, offsets, "the cards in view and the rows around them reach two pages")

	s.deps.Active = func() *Source { return nil }
	assert.Nil(t, s.Load())
	assert.Nil(t, s.fetch([]int{3}))
}

// TestLoadFavorites covers Favorites only asking the favorites for the pages, and an artist's
// albums naming the artist in the order chosen for them.
func TestLoadFavorites(t *testing.T) {
	t.Parallel()

	files := &designtest.AlbumsBrowser{Listing: designtest.BoardAlbums(), Total: designtest.AlbumsCount}
	favs := &designtest.AlbumsBrowser{Listing: designtest.BoardAlbums()[:3], Total: 3}
	s, _ := newState(t, files, favs)

	settle(t, s, s.ListFavorites())
	require.Len(t, favs.Queries, 1)
	assert.Empty(t, files.Queries)

	s.Filter(Artist{Ref: "ar-1", Name: "Air"})
	s.Show()
	settle(t, s, s.Load())

	require.Len(t, files.Queries, 1, "one artist's albums list in an order alone")
	assert.Equal(t, "ar-1", files.Queries[0].Artist)
	assert.Equal(t, media.SortYear, files.Queries[0].Sort)
}

// TestLoadReadsOrder covers the order in use read at every ask: the order chosen for every album
// while the active source offers it, recently added once a new listing of the source offers it no
// more, and the chosen order again once the source offers it again.
func TestLoadReadsOrder(t *testing.T) {
	t.Parallel()

	files := &designtest.AlbumsBrowser{Listing: designtest.BoardAlbums(), Total: designtest.AlbumsCount}
	sorts := localSorts()
	s, _ := newState(t, files, nil)
	s.deps.Active = func() *Source { return &Source{Browser: files, Key: sources.LocalKey, Name: "Local", Sorts: sorts} }

	// asked lists the source again from the top and returns the order its first page was asked in.
	asked := func() media.AlbumSort {
		s.Show()
		settle(t, s, s.Load())
		require.NotEmpty(t, files.Queries)

		return files.Queries[len(files.Queries)-1].Sort
	}

	settle(t, s, s.SortBy(media.SortName))
	assert.Equal(t, media.SortName, asked())

	sorts = []media.AlbumSort{media.SortAdded}
	assert.Equal(t, media.SortAdded, asked(), "the source offers the chosen order no more")

	sorts = localSorts()
	assert.Equal(t, media.SortName, asked(), "the order is read at every ask")
}
