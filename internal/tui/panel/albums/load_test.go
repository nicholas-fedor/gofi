// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package albums

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"sync/atomic"
	"testing"
	"time"

	tea "charm.land/bubbletea/v2"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/internal/catalog"
	"github.com/nicholas-fedor/gofi/internal/library/favorites"
	"github.com/nicholas-fedor/gofi/internal/source"
	"github.com/nicholas-fedor/gofi/internal/tui/components/list"
	"github.com/nicholas-fedor/gofi/internal/tui/components/paging"
	"github.com/nicholas-fedor/gofi/internal/tui/designtest"
	"github.com/nicholas-fedor/gofi/internal/tui/panel"
)

// favoritesFake lists the favorites it holds, newest first as they are held, or fails with err.
type favoritesFake struct {
	// err fails every call when set.
	err error
	// held are the favorites.
	held []favorites.Favorite
}

// tracksFake is a source's browser that lists no albums and gives every album the same tracks, or
// fails when err is set.
type tracksFake struct {
	// err fails every call when set.
	err error
	// tracks are the tracks of every album.
	tracks []catalog.Track
}

// overlapFake is a source's browser whose AlbumTracks calls each wait until want of them run at
// once. A call waits up to a second and fails when they do not.
type overlapFake struct {
	tracksFake

	// all closes once want calls run.
	all chan struct{}
	// calls counts the calls.
	calls atomic.Int64
	// want is how many calls must run at once.
	want int64
}

// testGen is the generation the test listings belong to.
const testGen = 1

// The failures of the fakes.
var (
	// errNoOverlap is the failure of a call to the fake that waits for its calls to run at once,
	// when the call ran alone.
	errNoOverlap = errors.New("the lookups did not run at once")
	// errOffline is the failure of a fake that is down.
	errOffline = errors.New("offline")
)

// The fakes serve the favorite albums' tests.
var (
	_ panel.FavoriteLister = (*favoritesFake)(nil)
	_ source.Browser       = (*tracksFake)(nil)
	_ source.Browser       = (*overlapFake)(nil)
)

// From returns the page of the held favorites of a kind from the source with key.
//
// Parameters:
//   - _: unused.
//   - kind: the kind.
//   - key: the source's key.
//   - query: the page.
//
// Returns:
//   - catalog.Page[favorites.Favorite]: the page, with every match counted as its total.
//   - error: f.err.
func (f *favoritesFake) From(
	_ context.Context, kind favorites.Kind, key string, query catalog.ListQuery,
) (catalog.Page[favorites.Favorite], error) {
	if f.err != nil {
		return catalog.Page[favorites.Favorite]{}, f.err
	}

	var found []favorites.Favorite

	for _, fav := range f.held {
		if fav.Kind == kind && fav.Source == key {
			found = append(found, fav)
		}
	}

	page := found[min(query.Offset, len(found)):]
	if query.Limit > 0 {
		page = page[:min(query.Limit, len(page))]
	}

	return catalog.Page[favorites.Favorite]{Items: page, Total: len(found)}, nil
}

// AlbumTracks waits until want calls run, then returns the tracks.
//
// Parameters:
//   - ctx: bounds the wait.
//   - _: unused.
//
// Returns:
//   - []catalog.Track: the tracks.
//   - error: the failure of a call that ran alone for a second, or the cause of ctx.
func (f *overlapFake) AlbumTracks(ctx context.Context, _ string) ([]catalog.Track, error) {
	if f.calls.Add(1) == f.want {
		close(f.all)
	}

	select {
	case <-f.all:
		return f.tracks, nil
	case <-time.After(time.Second):
		return nil, errNoOverlap
	case <-ctx.Done():
		return nil, context.Cause(ctx)
	}
}

// AlbumTracks returns the tracks, or the failure.
//
// Parameters:
//   - _: unused.
//   - _: unused.
//
// Returns:
//   - []catalog.Track: the tracks.
//   - error: f.err.
func (f *tracksFake) AlbumTracks(context.Context, string) ([]catalog.Track, error) {
	return f.tracks, f.err
}

// Albums lists nothing.
//
// Parameters:
//   - _: unused.
//   - _: unused.
//
// Returns:
//   - catalog.Page[catalog.Album]: an empty page.
//   - error: always nil.
func (*tracksFake) Albums(context.Context, catalog.AlbumQuery) (catalog.Page[catalog.Album], error) {
	return catalog.Page[catalog.Album]{Items: nil, Total: 0}, nil
}

// pagerOf returns a pager that serves the pages of a listing of albums as a source with pages of
// [paging.DefaultPageSize] albums does. It fails the pages given.
//
// Parameters:
//   - albums: the albums the listing holds.
//   - total: the listing's total, as the source reports it.
//   - failed: the pages that fail.
//
// Returns:
//   - list.Pager[catalog.Album]: the pager.
func pagerOf(albums []catalog.Album, total int, failed ...int) list.Pager[catalog.Album] {
	return func(_ context.Context, offset, _ int) (catalog.Page[catalog.Album], error) {
		index := offset / paging.DefaultPageSize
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
	l.Reset(source.LocalKey, testGen, pager)

	return l
}

// landAll runs the commands a load returned and lands each page they deliver in a list.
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
			// Nothing else is asked.
		}
	}

	return pages
}

// listingPage returns one page of a listing as a source with pages of [paging.DefaultPageSize]
// albums returns it.
func listingPage(albums []catalog.Album, index, total int) catalog.Page[catalog.Album] {
	first := min(index*paging.DefaultPageSize, len(albums))
	last := min(first+paging.DefaultPageSize, len(albums))

	return catalog.Page[catalog.Album]{Items: albums[first:last], Total: total}
}

// boardList returns the design albums with the first page loaded and the total known, as the
// boards list them.
//
// Parameters:
//   - t: the test.
//
// Returns:
//   - *list.List[catalog.Album]: the list.
func boardList(t *testing.T) *list.List[catalog.Album] {
	t.Helper()

	l := listOf(pagerOf(designtest.BoardAlbums(), designtest.AlbumsCount))
	landAll(t, l, l.Load(t.Context(), testGen))

	return l
}

// TestPager covers the pager asking the active source for one page at its offset, in the order in
// use. It also covers the pager wrapping its failure.
func TestPager(t *testing.T) {
	t.Parallel()

	files := &designtest.AlbumsBrowser{Listing: designtest.AlbumListing(source.LocalKey, 250), Total: 250}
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

// TestLoad covers the pages around the cursor asked for under the lineup's generation, in the
// order in use. The pages cover the list's rows or the grid's cards. Nothing is asked once they
// are asked for or while there is no source.
func TestLoad(t *testing.T) {
	t.Parallel()

	files := &designtest.AlbumsBrowser{Listing: designtest.BoardAlbums(), Total: designtest.AlbumsCount}
	s, lineup := newState(t, files, nil)

	ctx, cancel := context.WithCancel(t.Context())
	cancel()

	lineup.ctx = ctx //nolint:fatcontext // The generation runs under a context the test ended.

	settle(t, s, s.Load())

	require.Len(t, files.Queries, 1)
	assert.Equal(t, catalog.AlbumQuery{Artist: "", Offset: 0, Limit: paging.DefaultPageSize, Sort: catalog.SortAdded},
		files.Queries[0])
	require.ErrorIs(t, lineup.reports[0].err, context.Canceled, "the request runs under the generation's context")

	lineup.ctx = t.Context()
	s.Show()
	settle(t, s, s.Load())
	assert.Nil(t, s.Load(), "the pages around the cursor have loaded")

	s.albums.Point(140)
	showGrid(s, 136, 43)

	before := len(files.Queries)
	settle(t, s, s.Load())

	offsets := make([]int, 0, len(files.Queries))
	for _, query := range files.Queries[before:] {
		offsets = append(offsets, query.Offset)
	}

	assert.Equal(t, []int{100, 200}, offsets, "the cards in view and the rows around them reach two pages")

	lineupOf(s).list = nil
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
	assert.Equal(t, catalog.SortYear, files.Queries[0].Sort)
}

// TestLoadReadsOrder covers the order in use read at every ask:
//   - the order chosen for every album while the active source offers it.
//   - recently added once a new listing of the source offers it no more.
//   - the chosen order again once the source offers it again.
func TestLoadReadsOrder(t *testing.T) {
	t.Parallel()

	files := &designtest.AlbumsBrowser{Listing: designtest.BoardAlbums(), Total: designtest.AlbumsCount}
	s, _ := newState(t, files, nil)

	// asked lists the source again from the top, offering offered, and returns the order its
	// first page was asked in.
	asked := func(offered []catalog.AlbumSort) catalog.AlbumSort {
		lineupOf(s).list[0].Sorts = offered

		s.Show()
		settle(t, s, s.Load())
		require.NotEmpty(t, files.Queries)

		return files.Queries[len(files.Queries)-1].Sort
	}

	settle(t, s, s.SortBy(catalog.SortName))
	assert.Equal(t, catalog.SortName, asked(localSorts()))
	assert.Equal(t, catalog.SortAdded, asked([]catalog.AlbumSort{catalog.SortAdded}), "the source offers the chosen order no more")
	assert.Equal(t, catalog.SortName, asked(localSorts()), "the order is read at every ask")
}

// TestPageReports covers the outcome of every page of albums that lands setting the status of its
// source. The total of a listing of every album that tells it becomes the source's count. A page
// from an old generation and a page of another source say nothing.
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

			s, lineup := newState(t, &designtest.AlbumsBrowser{}, nil)
			_ = s.Load()

			gen := lineup.gen
			if tt.stale {
				gen--
			}

			page := listingPage(designtest.AlbumListing(source.LocalKey, 150), 0, tt.total)
			cmd, ok := s.Update(pageMsg{
				Err: tt.err, Key: tt.key, Page: page, Index: 0, Gen: gen,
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

// TestPageCounts covers the totals that do not count the source: one artist's albums, a random
// sample and the favorites alone.
func TestPageCounts(t *testing.T) {
	t.Parallel()

	// tests lists each listing that says nothing of the source's count.
	tests := []struct {
		name  string
		ready func(s *State)
	}{
		{name: "an artist's albums", ready: func(s *State) { s.Filter(Artist{Ref: "ar-1", Name: "Air"}) }},
		{name: "a random sample", ready: func(s *State) {
			s.order.offer(serverSorts())
			s.order.all = catalog.SortRandom
		}},
		{name: "the favorites", ready: func(s *State) { s.order.favorites = true }},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			listing := designtest.AlbumListing(source.LocalKey, 30)
			files := &designtest.AlbumsBrowser{Listing: listing, ByArtist: map[string][]catalog.Album{"ar-1": listing}, Total: 30}
			s, lineup := newState(t, files, files)
			tt.ready(s)

			settle(t, s, s.Load())

			length, _ := s.Length()
			assert.Equal(t, 30, length, "the page lands")
			assert.Empty(t, lineup.tallies)
		})
	}
}

// TestPageFailure covers a page that fails. The listing stops asking for more and the cursor
// gives up on its held album. With no source, no page lands.
func TestPageFailure(t *testing.T) {
	t.Parallel()

	files := &designtest.AlbumsBrowser{Err: errRefused}
	s, _ := newState(t, files, nil)
	s.held = "7"

	settle(t, s, s.Load())

	assert.Empty(t, s.held)
	require.ErrorIs(t, s.albums.Err(), errRefused)
	assert.Nil(t, s.Load(), "a failed listing asks for nothing more")

	lineupOf(s).list = nil
	s.Show()

	_, ok := s.Update(pageMsg{
		Err: nil, Key: source.LocalKey, Page: listingPage(nil, 0, 0), Index: 0, Gen: 1,
	})
	require.True(t, ok)

	length, more := s.Length()
	assert.Zero(t, length, "no page lands without a source")
	assert.True(t, more)
}

// TestPageKeepsAlbum covers the cursor going back to its held album once the album's row lands,
// and giving up on an album that is not near enough once every page around the cursor landed.
func TestPageKeepsAlbum(t *testing.T) {
	t.Parallel()

	files := &designtest.AlbumsBrowser{Listing: designtest.AlbumListing(source.LocalKey, 30), Total: 30}
	s, _ := newState(t, files, nil)
	s.held = "7"

	settle(t, s, s.Load())
	assert.Equal(t, 7, s.Cursor())
	assert.Empty(t, s.held)

	s.Show()
	s.held = "gone"

	settle(t, s, s.Load())
	assert.Equal(t, 0, s.Cursor())
	assert.Empty(t, s.held, "an album that is not near enough is given up on")
}

// TestUpdateOthers covers the messages the view leaves to its caller, such as a key press.
func TestUpdateOthers(t *testing.T) {
	t.Parallel()

	s, _ := newState(t, &designtest.AlbumsBrowser{}, nil)

	for _, msg := range []tea.Msg{panel.ToastMsg{}, tea.KeyPressMsg{Code: tea.KeyEnter}} {
		cmd, ok := s.Update(msg)

		assert.False(t, ok)
		assert.Nil(t, cmd)
	}
}

// TestUpdateOpenAlbum covers the TUI's hand-off of an album to open: the view drops an artist's
// filter, shows its listing, and opens the album's detail, loading its tracks and the first albums.
func TestUpdateOpenAlbum(t *testing.T) {
	t.Parallel()

	s, _ := newState(t, &designtest.AlbumsBrowser{}, nil)
	s.Filter(Artist{Ref: "Massive Attack", Name: "Massive Attack"})

	album := designtest.DetailAlbum()

	cmd, ok := s.Update(panel.OpenAlbumMsg{Album: album})
	require.True(t, ok)
	assert.NotNil(t, cmd)
	assert.Empty(t, s.Artist().Ref, "every album of the source shows under it")

	opened, ok := s.detail.Album()
	require.True(t, ok)
	assert.Equal(t, album, opened)
}

// TestUpdateListing covers the view following a new listing of the active source, whether it shows
// or not: another source drops the artist filter and the album detail, a refresh keeps them, a
// scan keeps the cursor's album to go back to, and a dropped filter lists every album. Each loads
// the first pages.
func TestUpdateListing(t *testing.T) {
	t.Parallel()

	artist := Artist{Ref: "ar-1", Name: "Massive Attack"}
	album := designtest.DetailAlbum()

	// tests lists each reason with the filter and detail it leaves.
	tests := []struct {
		name     string
		why      panel.Relist
		filtered bool
		detailed bool
	}{
		{"another source", panel.Switched, false, false},
		{"a refresh", panel.Refreshed, true, true},
		{"a dropped filter", panel.Unfiltered, false, true},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			s, _ := newState(t, &designtest.AlbumsBrowser{}, nil)
			s.Filter(artist)
			s.detail.Open(&album)

			cmd, ok := s.Update(panel.ListingMsg{Why: tt.why})
			require.True(t, ok)
			assert.NotNil(t, cmd, "the first pages load")
			assert.Equal(t, tt.filtered, s.Artist().Ref != "")

			_, open := s.detail.Album()
			assert.Equal(t, tt.detailed, open)
		})
	}

	s, _ := boardState(t)
	focused, ok := s.albums.Focused()
	require.True(t, ok)

	_, ok = s.Update(panel.ListingMsg{Why: panel.Rescanned})
	require.True(t, ok)
	assert.Equal(t, focused.Ref, s.held, "a scan goes back to the cursor's album once it lands")
}

// TestUpdateHandOffs covers what the TUI hands the Albums view alone or every view: a tab's key
// closes the album detail, and an artist to open lists the artist's albums with the detail closed.
func TestUpdateHandOffs(t *testing.T) {
	t.Parallel()

	s, _ := newState(t, &designtest.AlbumsBrowser{}, nil)
	album := designtest.DetailAlbum()

	s.detail.Open(&album)

	cmd, ok := s.Update(panel.TabKeyMsg{})
	require.True(t, ok)
	assert.Nil(t, cmd)

	_, open := s.detail.Album()
	assert.False(t, open, "a tab's key closes the detail")

	s.detail.Open(&album)

	cmd, ok = s.Update(panel.OpenArtistMsg{Artist: catalog.Artist{Source: source.LocalKey, Ref: "ar-1", Name: "Air"}})
	require.True(t, ok)
	assert.NotNil(t, cmd, "the artist's first albums load")
	assert.Equal(t, Artist{Ref: "ar-1", Name: "Air"}, s.Artist())

	_, open = s.detail.Album()
	assert.False(t, open)
}

// favoriteAlbum returns the favorite of an album of the local files, an hour long.
//
// Parameters:
//   - title: the album's title, which is also its ref.
//
// Returns:
//   - favorites.Favorite: the favorite.
func favoriteAlbum(title string) favorites.Favorite {
	return favorites.FromAlbum(&catalog.Album{
		Source: source.LocalKey, Ref: title, Title: title, Artist: "", Genre: "", Year: 0,
		Added: time.Time{}, Tracks: 0, Duration: time.Hour,
	})
}

// TestFavoriteBrowser covers the listing of a source's favorite albums:
//   - the source's alone, page by page.
//   - each with its tracks' count and length as its source gives them, or what its favorite
//     knows when they do not load.
//   - an album's tracks as the source lists them.
//   - favorites that cannot be listed.
func TestFavoriteBrowser(t *testing.T) {
	t.Parallel()

	ctx := t.Context()
	other := favorites.FromAlbum(&catalog.Album{Source: "subsonic:3", Ref: "al-9", Title: "Elsewhere"})
	lister := &favoritesFake{err: nil, held: []favorites.Favorite{
		favoriteAlbum("Blue Lines"), other, favoriteAlbum("Protection"), favoriteAlbum("Mezzanine"),
	}}
	files := &tracksFake{err: nil, tracks: []catalog.Track{
		{Title: "Angel", Duration: 6 * time.Minute}, {Title: "Teardrop", Duration: 5 * time.Minute},
	}}

	listing := favoriteAlbums{lister: lister, browser: files, key: source.LocalKey}

	page, err := listing.Albums(ctx, catalog.AlbumQuery{Artist: "", Offset: 1, Limit: 1})
	require.NoError(t, err)
	assert.Equal(t, 3, page.Total, "another source's favorite is left out")
	require.Len(t, page.Items, 1)
	assert.Equal(t, "Protection", page.Items[0].Title)
	assert.Equal(t, 2, page.Items[0].Tracks)
	assert.Equal(t, time.Hour, page.Items[0].Duration, "the longer of the two lengths stays")

	tracks, err := listing.AlbumTracks(ctx, "Mezzanine")
	require.NoError(t, err)
	assert.Len(t, tracks, 2)

	files.err = errOffline

	page, err = listing.Albums(ctx, catalog.AlbumQuery{Artist: "", Offset: 0, Limit: 0})
	require.NoError(t, err)
	assert.Equal(t, time.Hour, page.Items[0].Duration, "an album whose tracks do not load keeps its own")
	assert.Zero(t, page.Items[0].Tracks)

	_, err = listing.AlbumTracks(ctx, "Mezzanine")
	require.ErrorIs(t, err, errOffline)

	lister.err = errOffline

	_, err = listing.Albums(ctx, catalog.AlbumQuery{})
	require.ErrorIs(t, err, errOffline)
}

// TestFavoriteBrowserLookups covers looking up a page's albums at once rather than one after
// another.
func TestFavoriteBrowserLookups(t *testing.T) {
	t.Parallel()

	lister := &favoritesFake{err: nil, held: []favorites.Favorite{
		favoriteAlbum("Heligoland"), favoriteAlbum("Blue Lines"), favoriteAlbum("Protection"),
	}}
	files := &overlapFake{
		err: nil, tracks: []catalog.Track{{Title: "Angel", Duration: 6 * time.Minute}},
		all: make(chan struct{}), calls: atomic.Int64{}, want: 3,
	}

	page, err := favoriteAlbums{lister: lister, browser: files, key: source.LocalKey}.Albums(t.Context(),
		catalog.AlbumQuery{Artist: "", Offset: 0, Limit: 3})
	require.NoError(t, err)
	require.Len(t, page.Items, 3)

	for _, album := range page.Items {
		assert.Equal(t, 1, album.Tracks, "%s is looked up beside the others", album.Title)
	}
}
