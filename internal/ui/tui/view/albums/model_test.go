// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package albums

import (
	"context"
	"errors"
	"testing"

	tea "charm.land/bubbletea/v2"
	"github.com/rs/zerolog"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/internal/playback"
	"github.com/nicholas-fedor/gofi/internal/sources"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/designtest"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/paging"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/view/albums/mocks"
)

// report is an outcome a source set was told about.
type report struct {
	// err is the outcome.
	err error
	// key is the source's key.
	key string
	// gen is the generation of the call.
	gen uint64
}

// fakeLineup is a source set with a generation the test can bump, which records the outcomes and
// the counts it is told about.
type fakeLineup struct {
	// ctx is the generation's context.
	ctx context.Context //nolint:containedctx // The fake hands out the generation's context.
	// tallies records the counts, by source.
	tallies map[string]int
	// reports records the outcomes, in order.
	reports []report
	// gen is the current generation.
	gen uint64
}

// loadedMsg is what the test's load delivers: how loading the items went, and the act's outcome.
type loadedMsg struct {
	// err is why the items could not be loaded, or nil.
	err error
	// actErr is the act's failure, or nil.
	actErr error
	// key is the key of the source the load reports for.
	key string
	// gen is the generation it reports for.
	gen uint64
}

// Main panels of the design boards, border included.
const (
	// compactWidth is the width of the compact layout's main panel at 80x24.
	compactWidth = 80
	// compactHeight is the height of the compact layout's main panel at 80x24.
	compactHeight = 17
	// fullWidth is the width of the full layout's main panel at 120x36.
	fullWidth = 96
	// fullHeight is the height of the full layout's main panel at 120x36.
	fullHeight = 29
	// compactRows is how many rows the list shows in the compact layout's main panel.
	compactRows = 13
	// fullRows is how many rows the list shows in the full layout's main panel.
	fullRows = 25
)

// errRefused is the failure the tests give a source.
var errRefused = errors.New("refused")

// Bump starts a new generation.
func (l *fakeLineup) Bump() {
	l.gen++
}

// Generation returns the current generation.
func (l *fakeLineup) Generation() (context.Context, uint64) {
	return l.ctx, l.gen
}

// Report records an outcome.
func (l *fakeLineup) Report(gen uint64, key string, err error) {
	l.reports = append(l.reports, report{err: err, key: key, gen: gen})
}

// Tallied records a count.
func (l *fakeLineup) Tallied(key string, total int) {
	l.tallies[key] = total
}

// localSorts returns the orders the local files list albums in.
func localSorts() []sources.AlbumSort {
	return []sources.AlbumSort{sources.SortAdded, sources.SortName, sources.SortArtist, sources.SortYear}
}

// serverSorts returns the orders a server lists albums in.
func serverSorts() []sources.AlbumSort {
	return []sources.AlbumSort{
		sources.SortAdded, sources.SortName, sources.SortArtist, sources.SortYear, sources.SortPlays, sources.SortRandom,
	}
}

// newState returns the Albums view of the local files, which files lists and which offer the
// local orders, in the full layout's main panel, with Favorites only offered, listing the
// favorites favs lists. The view shows the source but has loaded nothing.
func newState(t *testing.T, files, favs *designtest.AlbumsBrowser) (*State, *fakeLineup) {
	t.Helper()

	log := zerolog.Nop()
	lineup := &fakeLineup{ctx: t.Context(), tallies: map[string]int{}, reports: nil, gen: 1}
	src := &Source{Browser: files, Key: sources.LocalKey, Name: "Local", Sorts: localSorts()}

	var liked func(browser sources.Browser, key string) sources.Browser

	if favs != nil {
		liked = func(sources.Browser, string) sources.Browser { return favs }
	}

	s := New(Deps{
		Lineup: lineup, Ctrl: mocks.NewMockControls(t), Active: func() *Source { return src }, Favorites: liked,
		Now: designtest.BoardNow, Load: testLoad, Log: &log,
	})

	s.Show()
	s.Resize(fullRows, fullWidth, fullHeight)

	return s, lineup
}

// boardState returns the Albums view of the full layout boards: the local files' albums loaded
// around the cursor, with Moon Safari, the third album, under it.
func boardState(t *testing.T) (*State, *fakeLineup) {
	t.Helper()

	files := &designtest.AlbumsBrowser{Listing: designtest.BoardAlbums(), Total: designtest.AlbumsCount}
	s, lineup := newState(t, files, files)

	settle(t, s, s.Load())
	s.list.Cursor = designtest.AlbumsCursor

	return s, lineup
}

// testLoad loads the items and acts on them at once, and delivers how both went as a loadedMsg.
func testLoad(
	key string, gen uint64, items func(ctx context.Context) ([]playback.Item, error),
	act func(ctx context.Context, items []playback.Item) error,
) tea.Cmd {
	return func() tea.Msg {
		loaded, err := items(context.Background())
		if err != nil {
			return loadedMsg{err: err, actErr: nil, key: key, gen: gen}
		}

		return loadedMsg{err: nil, actErr: act(context.Background(), loaded), key: key, gen: gen}
	}
}

// settle runs cmd and every command it leads to, handing each message to the view, so the pages
// it asks for land.
//
// Returns:
//   - []tea.Msg: the messages the view did not take.
func settle(t *testing.T, s *State, cmd tea.Cmd) []tea.Msg {
	t.Helper()

	pending := []tea.Cmd{cmd}

	var others []tea.Msg

	for len(pending) > 0 {
		next := pending[0]
		pending = pending[1:]

		if next == nil {
			continue
		}

		switch msg := next().(type) {
		case nil:
			// The command delivered nothing.
		case tea.BatchMsg:
			pending = append(pending, msg...)
		default:
			follow, ok := s.Update(msg)
			if !ok {
				others = append(others, msg)
			}

			pending = append(pending, follow)
		}
	}

	return others
}

// deliver lands a page in win as a fetch that Missing asked for would.
func deliver(win *paging.Window[sources.Album], index int, page sources.Page[sources.Album]) {
	win.Request(index)
	win.Store(index, page)
}

// failPage fails a page in win as a fetch that Missing asked for would.
func failPage(win *paging.Window[sources.Album], index int) {
	win.Request(index)
	win.Fail(index, errRefused)
}

// listingPage returns one page of a listing as a source with pages of [paging.DefaultPageSize]
// albums returns it.
func listingPage(albums []sources.Album, index, total int) sources.Page[sources.Album] {
	first := min(index*paging.DefaultPageSize, len(albums))
	last := min(first+paging.DefaultPageSize, len(albums))

	return sources.Page[sources.Album]{Items: albums[first:last], Total: total}
}

// boardWindow returns the design albums with the first page loaded and the total known, as the
// boards list them.
func boardWindow() *paging.Window[sources.Album] {
	win := paging.NewWindow[sources.Album](paging.DefaultPageSize)
	deliver(win, 0, listingPage(designtest.BoardAlbums(), 0, designtest.AlbumsCount))

	return win
}

// TestNew covers a new view listing nothing, in the session's default orders, with one card in
// view until the panel is measured.
func TestNew(t *testing.T) {
	t.Parallel()

	log := zerolog.Nop()
	s := New(Deps{
		Lineup: nil, Ctrl: nil, Active: func() *Source { return nil }, Favorites: nil, Now: nil, Load: nil, Log: &log,
	})

	assert.Empty(t, s.Source())
	assert.Equal(t, Artist{Ref: "", Name: ""}, s.Artist())
	assert.Equal(t, sources.SortYear, s.order.artist)
	assert.Equal(t, sources.SortAdded, s.order.all)
	assert.Equal(t, 1, s.grid.Visible())
	assert.Nil(t, s.Load(), "there is no source to list")
}

// TestShow covers listing the active source from the top: its name, its orders, and an empty
// listing with the cursor at the top and no album held, and no source, which names none and
// offers recently added alone.
func TestShow(t *testing.T) {
	t.Parallel()

	s, _ := boardState(t)
	s.held = "7"
	s.list = paging.Position{Cursor: 9, Offset: 4}

	s.Show()

	assert.Equal(t, "Local", s.Source())
	assert.Equal(t, localSorts(), s.Orders())
	assert.Equal(t, paging.Position{Cursor: 0, Offset: 0}, s.list)
	assert.Empty(t, s.held)

	length, more := s.Length()
	assert.Zero(t, length)
	assert.True(t, more)

	s.deps.Active = func() *Source { return nil }
	s.Show()

	assert.Empty(t, s.Source())
	assert.Equal(t, []sources.AlbumSort{sources.SortAdded}, s.Orders())
}

// TestRelist covers listing the local files again with the cursor kept: the album under it is
// held, so the cursor goes back to it once its row lands, and a cursor on no loaded album holds
// nothing.
func TestRelist(t *testing.T) {
	t.Parallel()

	s, _ := boardState(t)

	s.Relist()

	assert.Equal(t, designtest.BoardAlbums()[designtest.AlbumsCursor].Ref, s.held)
	assert.Equal(t, designtest.AlbumsCursor, s.Cursor(), "the cursor stays")

	length, _ := s.Length()
	assert.Zero(t, length, "the listing is dropped")

	s.Relist()
	assert.Empty(t, s.held, "no album is under the cursor")
}

// TestKeep covers the cursor going back to the held album once its row lands, and staying while
// the album has not landed.
func TestKeep(t *testing.T) {
	t.Parallel()

	s, _ := boardState(t)
	s.held = "nowhere"

	s.keep()
	assert.Equal(t, designtest.AlbumsCursor, s.Cursor())
	assert.Equal(t, "nowhere", s.held)

	s.held = "7"

	s.keep()
	assert.Equal(t, 7, s.Cursor())
	assert.Empty(t, s.held)
}

// TestResize covers a resize keeping the cursor in view of the rows that show and fitting the
// grid to the panel.
func TestResize(t *testing.T) {
	t.Parallel()

	s, _ := boardState(t)
	s.list.Cursor = 40

	s.Resize(compactRows, compactWidth, compactHeight)

	assert.Equal(t, 40-compactRows+1, s.list.Offset)

	cols, rows := s.GridSize()
	assert.Equal(t, 4, cols)
	assert.Equal(t, 1, rows)

	s.Resize(-3, compactWidth, compactHeight)
	assert.Zero(t, s.rows)
}

// TestFilter covers the artist filter, which the breadcrumb and the next listing read.
func TestFilter(t *testing.T) {
	t.Parallel()

	s, _ := newState(t, &designtest.AlbumsBrowser{}, nil)
	artist := Artist{Ref: designtest.AlbumsArtist, Name: designtest.AlbumsArtist}

	s.Filter(artist)
	assert.Equal(t, artist, s.Artist())

	require.False(t, s.FavoritesOffered(), "gofi keeps no favorites")
}
