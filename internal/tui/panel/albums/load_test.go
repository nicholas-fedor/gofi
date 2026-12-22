// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package albums

import (
	"context"
	"fmt"
	"slices"
	"testing"

	tea "charm.land/bubbletea/v2"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/internal/catalog"
	"github.com/nicholas-fedor/gofi/internal/source"
	"github.com/nicholas-fedor/gofi/internal/tui/components/list"
	"github.com/nicholas-fedor/gofi/internal/tui/designtest/library"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/ask"
	"github.com/nicholas-fedor/gofi/internal/tui/panel/view"
)

// testGen is the generation the test listings belong to.
const testGen = 1

// pagerOf returns a pager that serves the pages of a listing of albums as a source with pages of
// [catalog.DefaultPageSize] albums does, except the pages given, which fail.
//
// Parameters:
//   - albums: the albums of the listing.
//   - total: the listing's total.
//   - failed: the pages that fail.
//
// Returns:
//   - list.Pager[catalog.Album]: the pager.
func pagerOf(albums []catalog.Album, total int, failed ...int) list.Pager[catalog.Album] {
	return func(_ context.Context, offset, _ int) (catalog.Page[catalog.Album], error) {
		index := offset / catalog.DefaultPageSize
		if slices.Contains(failed, index) {
			return catalog.Page[catalog.Album]{}, errRefused
		}

		return listingPage(albums, index, total), nil
	}
}

// listOf returns a list of albums of the local files in generation 1. It asks pager for its
// pages, and nothing is asked for yet.
//
// Parameters:
//   - pager: the pager.
//
// Returns:
//   - *list.List[catalog.Album]: the list.
func listOf(pager list.Pager[catalog.Album]) *list.List[catalog.Album] {
	l := list.New(func(page list.PageMsg[catalog.Album]) tea.Msg { return pageMsg{PageMsg: page} })
	l.Reset(source.LocalKey, testGen, pager, catalog.Paging{})

	return l
}

// landAll runs the commands a load returned and stores each page they deliver in a list.
//
// Parameters:
//   - t: the test.
//   - l: the list.
//   - cmd: the commands.
func landAll(t *testing.T, l *list.List[catalog.Album], cmd tea.Cmd) {
	t.Helper()

	for _, msg := range run(cmd) {
		l.Land(&msg.PageMsg, testGen)
	}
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
			// Any other message is dropped.
		}
	}

	return pages
}

// listingPage returns one page of a listing as a source with pages of [catalog.DefaultPageSize]
// albums returns it.
//
// Parameters:
//   - albums: the whole listing.
//   - index: the page's index, from 0.
//   - total: the total the source reports.
//
// Returns:
//   - catalog.Page[catalog.Album]: the page.
func listingPage(albums []catalog.Album, index, total int) catalog.Page[catalog.Album] {
	first := min(index*catalog.DefaultPageSize, len(albums))
	last := min(first+catalog.DefaultPageSize, len(albums))

	return catalog.Page[catalog.Album]{Items: albums[first:last], Total: total}
}

// boardList returns the design albums with the first page loaded and the total known.
//
// Parameters:
//   - t: the test.
//
// Returns:
//   - *list.List[catalog.Album]: the list.
func boardList(t *testing.T) *list.List[catalog.Album] {
	t.Helper()

	l := listOf(pagerOf(library.BoardAlbums(), library.AlbumsCount))
	landAll(t, l, l.Load(t.Context(), testGen))

	return l
}

// TestPager covers the pager asking the active source for one page at its offset, in the order in
// use, and wrapping its failure.
func TestPager(t *testing.T) {
	t.Parallel()

	files := &library.AlbumsBrowser{Listing: library.AlbumListing(source.LocalKey, 250), Total: 250}
	s, _ := newState(t, files, nil)
	src, _ := lineupOf(s).Active()
	pager := s.pager(&src)

	page, err := pager(t.Context(), 200, 100)
	require.NoError(t, err)
	assert.Len(t, page.Items, 50, "the last page is short")
	assert.Equal(t, []catalog.AlbumQuery{{Artist: "", Offset: 200, Limit: 100, Sort: catalog.SortAdded}}, files.Queries)

	files.Err = errRefused

	_, err = pager(t.Context(), 0, 100)
	require.ErrorIs(t, err, errRefused)
	require.ErrorContains(t, err, "load albums")
}

// TestLoad covers the pages around the cursor asked for under the lineup's generation, in the order
// in use. The pages cover the list's rows or the grid's cards. A load returns no command once the
// pages are requested or while there is no source.
func TestLoad(t *testing.T) {
	t.Parallel()

	files := &library.AlbumsBrowser{Listing: library.BoardAlbums(), Total: library.AlbumsCount}
	s, lineup := newState(t, files, nil)

	ctx, cancel := context.WithCancel(t.Context())
	cancel()

	lineup.ctx = ctx //nolint:fatcontext // The generation runs under a context the test ended.

	settle(t, s, s.load())

	require.Len(t, files.Queries, 1)
	assert.Equal(t, catalog.AlbumQuery{Artist: "", Offset: 0, Limit: catalog.DefaultPageSize, Sort: catalog.SortAdded},
		files.Queries[0])
	require.ErrorIs(t, lineup.reports[0].err, context.Canceled, "the request runs under the generation's context")

	lineup.ctx = t.Context()
	s.Show()
	settle(t, s, s.load())
	assert.Nil(t, s.load(), "the pages around the cursor have loaded")

	s.albums.Point(140)
	showGrid(s, 136, 43)

	before := len(files.Queries)
	settle(t, s, s.load())

	offsets := make([]int, 0, len(files.Queries))
	for _, query := range files.Queries[before:] {
		offsets = append(offsets, query.Offset)
	}

	assert.Equal(t, []int{100, 200}, offsets, "the cards in view and the rows around them reach two pages")

	lineupOf(s).list = nil
	assert.Nil(t, s.load())
}

// TestLoadFavorites covers Favorites only requesting the pages from the favorites, and an artist's
// albums being requested by the artist's ref in the order chosen for them.
func TestLoadFavorites(t *testing.T) {
	t.Parallel()

	files := &library.AlbumsBrowser{Listing: library.BoardAlbums(), Total: library.AlbumsCount}
	favs := &library.AlbumsBrowser{Listing: library.BoardAlbums()[:3], Total: 3}
	s, _ := newState(t, files, favs)

	settle(t, s, s.toggleFavorites())
	require.Len(t, favs.Queries, 1)
	assert.Empty(t, files.Queries)

	s.filter(listedArtist{Ref: "ar-1", Name: "Air"})
	s.Show()
	settle(t, s, s.load())

	require.Len(t, files.Queries, 1, "one artist's albums list in an order alone")
	assert.Equal(t, "ar-1", files.Queries[0].Artist)
	assert.Equal(t, catalog.SortYear, files.Queries[0].Sort)
}

// TestLoadReadsOrder covers the order in use read at every ask:
//   - the order chosen for every album while the active source offers it.
//   - recently added once a new listing of the source offers it no more.
//   - the chosen order again once the source offers it again.
func TestLoadReadsOrder(t *testing.T) {
	t.Parallel()

	files := &library.AlbumsBrowser{Listing: library.BoardAlbums(), Total: library.AlbumsCount}
	s, _ := newState(t, files, nil)

	// asked lists the source again from the top, offering offered, and returns the order its
	// first page was asked in.
	asked := func(offered []catalog.AlbumSort) catalog.AlbumSort {
		lineupOf(s).list[0].Sorts = offered

		s.Show()
		settle(t, s, s.load())
		require.NotEmpty(t, files.Queries)

		return files.Queries[len(files.Queries)-1].Sort
	}

	settle(t, s, s.sortBy(catalog.SortName))
	assert.Equal(t, catalog.SortName, asked(localSorts()))
	assert.Equal(t, catalog.SortAdded, asked([]catalog.AlbumSort{catalog.SortAdded}), "the source offers the chosen order no more")
	assert.Equal(t, catalog.SortName, asked(localSorts()), "the order is read at every ask")
}

// TestPageReports covers the outcome of each page of albums that is taken in setting the status of
// its source.
//
// When the listing is of every album and its page has a total, that total becomes the source's
// count. A page from an old generation and a page of another source set nothing.
func TestPageReports(t *testing.T) {
	t.Parallel()

	refused := fmt.Errorf("load albums: %w", errRefused)
	canceled := fmt.Errorf("load albums: %w", context.Canceled)

	// tests lists each page with whether it lands and the count the source ends with.
	tests := []struct {
		err     error
		name    string
		key     string
		total   int
		stale   bool
		lands   bool
		counted bool
	}{
		{name: "success with a total", key: source.LocalKey, total: 30, lands: true, counted: true},
		{name: "success without a total", key: source.LocalKey, total: catalog.TotalUnknown, lands: true},
		{name: "failure", key: source.LocalKey, err: refused, lands: true},
		{name: "canceled", key: source.LocalKey, err: canceled, lands: true},
		{name: "old generation", key: source.LocalKey, total: 30, stale: true},
		{name: "another source", key: "server:1", total: 30},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			s, lineup := newState(t, &library.AlbumsBrowser{}, nil)
			_ = s.load()

			gen := lineup.gen
			if tt.stale {
				gen--
			}

			page := listingPage(library.AlbumListing(source.LocalKey, 150), 0, tt.total)
			cmd, ok := s.Update(pageMsg{
				Err: tt.err, Key: tt.key, Page: page, Index: 0, Gen: gen, Run: s.albums.Run(),
			})

			require.True(t, ok)
			assert.Nil(t, cmd)
			assert.Equal(t, tt.lands, len(lineup.reports) == 1)

			count, counted := lineup.tallies[source.LocalKey]
			assert.Equal(t, tt.counted, counted)

			if tt.counted {
				assert.Equal(t, 30, count)
			}
		})
	}
}

// TestPageCounts covers the totals of one artist's albums, of a random sample, and of the favorites
// alone, which do not count the source.
func TestPageCounts(t *testing.T) {
	t.Parallel()

	// tests lists each listing that says nothing of the source's count.
	tests := []struct {
		name  string
		ready func(s *State)
	}{
		{name: "an artist's albums", ready: func(s *State) { s.filter(listedArtist{Ref: "ar-1", Name: "Air"}) }},
		{name: "a random sample", ready: func(s *State) {
			s.order.offer(serverSorts(), nil)
			s.order.all.Set(catalog.SortRandom)
		}},
		{name: "the favorites", ready: func(s *State) { s.order.favorites = true }},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			listing := library.AlbumListing(source.LocalKey, 30)
			files := &library.AlbumsBrowser{Listing: listing, ByArtist: map[string][]catalog.Album{"ar-1": listing}, Total: 30}
			s, lineup := newState(t, files, files)
			tt.ready(s)

			settle(t, s, s.load())

			length, _ := s.albums.Length()
			assert.Equal(t, 30, length, "the page lands")
			assert.Empty(t, lineup.tallies)
		})
	}
}

// TestPageFailure covers a page that fails, after which the listing stops asking for more, and a
// page that arrives while there is no source, which is dropped.
func TestPageFailure(t *testing.T) {
	t.Parallel()

	files := &library.AlbumsBrowser{Err: errRefused}
	s, _ := newState(t, files, nil)

	settle(t, s, s.load())

	require.ErrorIs(t, s.albums.Err(), errRefused)
	assert.Nil(t, s.load(), "a failed listing asks for nothing more")

	lineupOf(s).list = nil
	s.Show()

	_, ok := s.Update(pageMsg{
		Err: nil, Key: source.LocalKey, Page: listingPage(nil, 0, 0), Index: 0, Gen: 1,
	})
	require.True(t, ok)

	length, more := s.albums.Length()
	assert.Zero(t, length, "no page lands without a source")
	assert.True(t, more)
}

// TestPageKeepsAlbum covers the cursor going back to its album once the album's row loads again
// after the listing changed behind the view, and giving up on an album that is gone once every page
// around the cursor has loaded.
func TestPageKeepsAlbum(t *testing.T) {
	t.Parallel()

	files := &library.AlbumsBrowser{Listing: library.AlbumListing(source.LocalKey, 30), Total: 30}
	s, _ := newState(t, files, nil)

	settle(t, s, s.load())
	s.albums.Point(7)

	held, ok := s.albums.Focused()
	require.True(t, ok)

	added := catalog.Album{Source: source.LocalKey, Ref: "new", Title: "New", Artist: "Artist", Year: 2026}
	files.Listing, files.Total = append([]catalog.Album{added}, files.Listing...), 31

	s.rescan()
	settle(t, s, s.load())

	back, ok := s.albums.Focused()
	require.True(t, ok)
	assert.Equal(t, 8, s.albums.Cursor(), "the cursor follows its album a row down")
	assert.Equal(t, held.Ref, back.Ref)
	assert.False(t, s.albums.Holding())

	files.Listing, files.Total = append(files.Listing[:8:8], files.Listing[9:]...), 30

	s.rescan()
	settle(t, s, s.load())

	assert.Equal(t, 8, s.albums.Cursor(), "the cursor keeps its row")
	assert.False(t, s.albums.Holding(), "an album that is gone is given up on")
}

// TestUpdateOthers covers the messages the view leaves to its caller, such as a key press.
func TestUpdateOthers(t *testing.T) {
	t.Parallel()

	s, _ := newState(t, &library.AlbumsBrowser{}, nil)

	for _, msg := range []tea.Msg{ask.ToastMsg{}, tea.KeyPressMsg{Code: tea.KeyEnter}} {
		cmd, ok := s.Update(msg)

		assert.False(t, ok)
		assert.Nil(t, cmd)
	}
}

// TestUpdateOpenAlbum covers the TUI's hand-off of an album to open. The view drops an artist's
// filter, shows its listing, and opens the album's detail, loading its tracks and the first albums.
func TestUpdateOpenAlbum(t *testing.T) {
	t.Parallel()

	s, _ := newState(t, &library.AlbumsBrowser{}, nil)
	s.filter(listedArtist{Ref: "Massive Attack", Name: "Massive Attack"})

	album := library.DetailAlbum()

	cmd, ok := s.Update(view.OpenAlbumMsg{Album: album})
	require.True(t, ok)
	assert.NotNil(t, cmd)
	assert.Empty(t, s.artist.Ref, "every album of the source shows under it")

	opened, ok := s.detail.Album()
	require.True(t, ok)
	assert.Equal(t, album, opened)
}

// TestUpdateListing covers the view following a new listing of the active source, whether it shows
// or not. Another source drops the artist filter and the album detail, and a refresh keeps them. A
// scan keeps the cursor's album to go back to, and a dropped filter lists every album.
//
// Each loads the first pages.
func TestUpdateListing(t *testing.T) {
	t.Parallel()

	artist := listedArtist{Ref: "ar-1", Name: "Massive Attack"}
	album := library.DetailAlbum()

	// tests lists each reason with the filter and detail it leaves.
	tests := []struct {
		name     string
		why      view.Relist
		filtered bool
		detailed bool
	}{
		{"another source", view.Switched, false, false},
		{"a refresh", view.Refreshed, true, true},
		{"a dropped filter", view.Unfiltered, false, true},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			s, _ := newState(t, &library.AlbumsBrowser{}, nil)
			s.filter(artist)
			s.detail.Open(&album, "")

			cmd, ok := s.Update(view.ListingMsg{Why: tt.why})
			require.True(t, ok)
			assert.NotNil(t, cmd, "the first pages load")
			assert.Equal(t, tt.filtered, s.artist.Ref != "")

			_, open := s.detail.Album()
			assert.Equal(t, tt.detailed, open)
		})
	}

	s, _ := boardState(t)
	focused, ok := s.albums.Focused()
	require.True(t, ok)

	_, ok = s.Update(view.ListingMsg{Why: view.Rescanned})
	require.True(t, ok)
	assert.NotEmpty(t, focused.Ref)
	assert.True(t, s.albums.Holding(), "a scan goes back to the cursor's album once it lands")
}

// TestRescanTakesNewOrders covers a source that lists in more orders than before as its listing
// changes behind the view.
//
// The sort menu offers them, and the cursor keeps its album while the order in use stays. An order
// chosen before the source offered it comes into use, and its listing starts from the top.
func TestRescanTakesNewOrders(t *testing.T) {
	t.Parallel()

	s, lineup := boardState(t)
	copied := append(localSorts(), catalog.SortGenre)

	lineup.list[0].Sorts, lineup.list[0].Reversible = copied, copied

	_, ok := s.Update(view.ListingMsg{Why: view.Rescanned})
	require.True(t, ok)
	assert.Equal(t, copied, s.order.all.Menu())
	assert.True(t, s.albums.Holding(), "the same order goes back to the cursor's album")

	s, lineup = boardState(t)
	s.order.all.Set(catalog.SortGenre)
	require.Equal(t, catalog.SortAdded, s.order.inUse(s.artist), "the source lists no genre order yet")

	lineup.list[0].Sorts, lineup.list[0].Reversible = copied, copied

	cmd, ok := s.Update(view.ListingMsg{Why: view.Rescanned})
	require.True(t, ok)
	assert.NotNil(t, cmd, "the first pages load")
	assert.Equal(t, catalog.SortGenre, s.order.inUse(s.artist))
	assert.False(t, s.albums.Holding(), "another order lists from the top")
	assert.Zero(t, s.albums.Cursor())
}

// TestUpdateHandOffs covers what the TUI hands the Albums view alone or every view. A tab's key
// closes the album detail, and an artist to open lists the artist's albums with the detail closed.
func TestUpdateHandOffs(t *testing.T) {
	t.Parallel()

	s, _ := newState(t, &library.AlbumsBrowser{}, nil)
	album := library.DetailAlbum()

	s.detail.Open(&album, "")

	cmd, ok := s.Update(view.TabKeyMsg{})
	require.True(t, ok)
	assert.Nil(t, cmd)

	_, open := s.detail.Album()
	assert.False(t, open, "a tab's key closes the detail")

	s.detail.Open(&album, "")

	cmd, ok = s.Update(view.OpenArtistMsg{Artist: catalog.Artist{Source: source.LocalKey, Ref: "ar-1", Name: "Air"}})
	require.True(t, ok)
	assert.NotNil(t, cmd, "the artist's first albums load")
	assert.Equal(t, listedArtist{Ref: "ar-1", Name: "Air"}, s.artist)

	_, open = s.detail.Album()
	assert.False(t, open)
}

// TestLoadAsksFirstPage covers the request for a server's first page of albums. It is in the
// source's first order, at the source's page size, with no filter.
func TestLoadAsksFirstPage(t *testing.T) {
	t.Parallel()

	files := &library.AlbumsBrowser{Listing: library.BoardAlbums(), Total: library.AlbumsCount}
	s, lineup := newState(t, files, nil)

	src := &lineup.list[0]
	src.Key, src.Name, src.Sorts = "subsonic:1", "Navidrome", catalog.AlbumSorts()
	src.Paging = catalog.Paging{Rows: 500, Local: false}

	s.Show()

	before := len(files.Queries)
	settle(t, s, s.load())

	require.Greater(t, len(files.Queries), before)
	assert.Equal(t, catalog.AlbumQuery{Limit: 500, Sort: catalog.AlbumSorts()[0]}, files.Queries[before])
}
