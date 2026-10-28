// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package albums

import (
	"context"
	"slices"
	"testing"

	tea "charm.land/bubbletea/v2"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/internal/media"
	"github.com/nicholas-fedor/gofi/internal/source"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/designtest"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/paging"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/widget/list"
)

// testGen is the generation the test listings belong to.
const testGen = 1

// pagerOf returns a pager that serves the pages of a listing of albums as a source with pages of
// [paging.DefaultPageSize] albums does, failing the pages given.
//
// Parameters:
//   - albums: the albums the listing holds.
//   - total: the listing's total, as the source reports it.
//   - failed: the pages that fail.
//
// Returns:
//   - list.Pager[media.Album]: the pager.
func pagerOf(albums []media.Album, total int, failed ...int) list.Pager[media.Album] {
	return func(_ context.Context, offset, _ int) (media.Page[media.Album], error) {
		index := offset / paging.DefaultPageSize
		if slices.Contains(failed, index) {
			return media.Page[media.Album]{}, errRefused
		}

		return listingPage(albums, index, total), nil
	}
}

// listOf returns a list of albums of the local files under testGen that asks pager for its
// pages, with nothing asked for yet.
//
// Parameters:
//   - pager: the pager.
//
// Returns:
//   - *list.List[media.Album]: the list.
func listOf(pager list.Pager[media.Album]) *list.List[media.Album] {
	l := list.New(func(page list.PageMsg[media.Album]) tea.Msg { return pageMsg{PageMsg: page} })
	l.Reset(source.LocalKey, testGen, pager)

	return l
}

// landAll runs the commands a load returned and lands each page they deliver in a list.
//
// Parameters:
//   - t: the test.
//   - l: the list.
//   - cmd: the commands.
func landAll(t *testing.T, l *list.List[media.Album], cmd tea.Cmd) {
	t.Helper()

	for _, msg := range run(cmd) {
		l.Land(&msg.PageMsg, testGen)
	}
}

// asked runs the commands a load returned and returns the pages they asked for, in order,
// without landing them.
//
// Parameters:
//   - cmd: the commands.
//
// Returns:
//   - []int: the indexes of the pages.
func asked(cmd tea.Cmd) []int {
	msgs := run(cmd)
	pages := make([]int, 0, len(msgs))

	for _, msg := range msgs {
		pages = append(pages, msg.Index)
	}

	slices.Sort(pages)

	return pages
}

// run runs commands and the batches they return, and returns the pages they deliver.
//
// Parameters:
//   - cmd: the commands.
//
// Returns:
//   - []pageMsg: the pages.
func run(cmd tea.Cmd) []pageMsg {
	var pages []pageMsg

	for queue := []tea.Cmd{cmd}; len(queue) > 0; queue = queue[1:] {
		if queue[0] == nil {
			continue
		}

		switch msg := queue[0]().(type) {
		case tea.BatchMsg:
			queue = append(queue, msg...)
		case pageMsg:
			pages = append(pages, msg)
		default:
			// Nothing else is asked.
		}
	}

	return pages
}

// listingPage returns one page of a listing as a source with pages of [paging.DefaultPageSize]
// albums returns it.
func listingPage(albums []media.Album, index, total int) media.Page[media.Album] {
	first := min(index*paging.DefaultPageSize, len(albums))
	last := min(first+paging.DefaultPageSize, len(albums))

	return media.Page[media.Album]{Items: albums[first:last], Total: total}
}

// boardList returns the design albums with the first page loaded and the total known, as the
// boards list them.
//
// Parameters:
//   - t: the test.
//
// Returns:
//   - *list.List[media.Album]: the list.
func boardList(t *testing.T) *list.List[media.Album] {
	t.Helper()

	l := listOf(pagerOf(designtest.BoardAlbums(), designtest.AlbumsCount))
	landAll(t, l, l.Load(t.Context(), testGen))

	return l
}

// TestPager covers the pager asking the active source for one page at its offset, in the order in
// use, and wrapping its failure.
func TestPager(t *testing.T) {
	t.Parallel()

	files := &designtest.AlbumsBrowser{Listing: designtest.AlbumListing(source.LocalKey, 250), Total: 250}
	s, _ := newState(t, files, nil)
	pager := s.pager(s.deps.Active())

	page, err := pager(t.Context(), 200, 100)
	require.NoError(t, err)
	assert.Len(t, page.Items, 50, "the last page is short")
	assert.Equal(t, []media.AlbumQuery{{Artist: "", Offset: 200, Limit: 100, Sort: media.SortAdded}}, files.Queries)

	files.Err = errRefused

	_, err = pager(t.Context(), 0, 100)
	require.ErrorIs(t, err, errRefused)
	require.ErrorContains(t, err, "load albums")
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

	s.albums.Point(140)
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
	s.deps.Active = func() *Source { return &Source{Browser: files, Key: source.LocalKey, Name: "Local", Sorts: sorts} }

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
