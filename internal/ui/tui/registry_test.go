// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package tui

import (
	"context"
	"testing"

	tea "charm.land/bubbletea/v2"
	"github.com/rs/zerolog"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/mock"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/internal/playback"
	"github.com/nicholas-fedor/gofi/internal/source"
	sourcemocks "github.com/nicholas-fedor/gofi/internal/source/mocks"
	"github.com/nicholas-fedor/gofi/internal/ui/caption"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/designtest"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/keymap"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/layout"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/mocks"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/paging"
	tuiview "github.com/nicholas-fedor/gofi/internal/ui/tui/view"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/view/tracks"
)

// trackSource returns a connected source with key and name that browses through browser.
func trackSource(key, name string, browser source.Browser) source.Connection {
	return withCapabilities(source.Connection{
		Browser: browser, Searcher: nil, Err: nil, Key: key, Name: name, Kind: key, Status: source.StatusConnected,
		InSearch: true,
	})
}

// listingTracks returns a browser that lists n tracks of the source with key and reports total.
func listingTracks(t *testing.T, key string, n, total int) *designtest.TracksBrowser {
	t.Helper()

	return &designtest.TracksBrowser{
		Browser: sourcemocks.NewMockBrowser(t), Err: nil, Listing: designtest.TrackListing(key, n), Queries: nil,
		Total: total,
	}
}

// newPartTracks returns a Tracks view as the model makes it, in a panel height cells tall. It lists
// under a lineup of srcs of its own, with the first active. Favorites only lists liked, or nothing
// when it is nil. A controller mock with no expectations drives it. The view has not been opened,
// so it lists nothing yet.
//
// Parameters:
//   - t: the test.
//   - height: the height of the panel, border included.
//   - liked: what lists the favorite tracks, or nil while gofi keeps no favorites.
//   - srcs: the sources.
//
// Returns:
//   - *tracks.State: the view.
//   - *lineup: the lineup it lists under.
//   - *mocks.MockControls: the controller mock.
func newPartTracks(t *testing.T, height int, liked *designtest.TracksBrowser, srcs ...source.Connection) (
	*tracks.State, *lineup, *mocks.MockControls,
) {
	t.Helper()

	set := newLineup(t.Context(), srcs)
	ctrl := mocks.NewMockControls(t)
	log := zerolog.Nop()

	var favs tuiview.FavoriteLister
	if liked != nil {
		favs = liked
	}

	state := tracks.New(&tuiview.Runtime{
		Player: ctrl,
		Lineup: tabLineup{viewLineup: viewLineup{lineup: set, kind: kindTracks}, log: &log, title: tracks.Title},
		Call:   testCall(t),
		Load: func(
			string, uint64, func(ctx context.Context) ([]playback.Item, error),
			func(ctx context.Context, items []playback.Item) error,
		) tea.Cmd {
			require.Fail(t, "the test loads no album")

			return nil
		},
		Favorites: favs,
		State:     nil,
		Gone:      nil,
	})

	area := layout.Rect{Col: 0, Row: 0, Width: layout.FullMinWidth - layout.SidebarWidth, Height: height}
	require.Nil(t, state.Resize(area), "a view that is not open asks nothing")

	return state, set, ctrl
}

// landTrackPages runs cmd and every command the pages it delivers start, landing each page in
// state, until no command is left. It unpacks batches, as the program would.
//
// Parameters:
//   - t: the test.
//   - state: the view.
//   - cmd: the first command, or nil.
func landTrackPages(t *testing.T, state *tracks.State, cmd tea.Cmd) {
	t.Helper()

	pending := []tea.Cmd{cmd}
	for len(pending) > 0 {
		next := pending[0]
		pending = pending[1:]

		if next == nil {
			continue
		}

		msg := next()
		if batch, ok := msg.(tea.BatchMsg); ok {
			pending = append(pending, batch...)

			continue
		}

		follow, ok := state.Update(msg)
		require.True(t, ok, "%T is the view's", msg)

		pending = append(pending, follow)
	}
}

// boardTrackView returns the Tracks view the 120x36 board shows. It lists the local files with the
// board's first page landed, a total of 8,412 tracks and the cursor on Reckoner. The second page
// the view asks for stays in flight.
//
// Parameters:
//   - t: the test.
//
// Returns:
//   - *tracks.State: the view.
func boardTrackView(t *testing.T) *tracks.State {
	t.Helper()

	browser := &designtest.TracksBrowser{
		Browser: sourcemocks.NewMockBrowser(t), Err: nil, Listing: designtest.BoardTracks(), Queries: nil,
		Total: designtest.TracksTotal,
	}
	state, _, _ := newPartTracks(t, panelHeight(36), nil, trackSource(source.LocalKey, localName, browser))

	cmd := state.Open()
	require.NotNil(t, cmd)

	msg := cmd()
	if batch, ok := msg.(tea.BatchMsg); ok {
		msg = batch[0]()
	}

	follow, ok := state.Update(msg)
	require.True(t, ok)
	require.Nil(t, follow, "the rows around the cursor have loaded")

	picked, ok := state.Click(tracks.RowZone{Index: designtest.TracksCursor})
	require.True(t, ok)
	require.Nil(t, picked)

	return state
}

// titleOf returns a tab's name, as the view's table of tabs holds it.
//
// Parameters:
//   - open: the tab.
//
// Returns:
//   - string: the name.
func titleOf(open tab) string {
	vw := view{tabs: tabSpecs()}

	return vw.spec(open).title
}

// TestTabSpecs covers the table of tabs. It holds one entry for each tab, in the order of their
// numbers, each with a name and, once the model registered its parts, a panel to draw: the part's
// or the tab's own. The zero entry stands for no tab.
func TestTabSpecs(t *testing.T) {
	t.Parallel()

	m, _ := fullTestModel(t)
	specs := m.view.tabs
	require.Len(t, specs, len(tabs()))

	vw := &m.view

	for i, each := range tabs() {
		assert.Equal(t, each, specs[i].kind, "the table follows the tabs' numbers")
		assert.NotEmpty(t, vw.spec(each).title)
		assert.True(t, vw.spec(each).part != nil || vw.spec(each).draw != nil, "tab %d draws", each)
	}

	assert.Equal(t, tab(0), vw.spec(0).kind)
}

// TestTracksInModel covers the Tracks view in the model. 3 opens it on the active source's first
// page. The end key pages to the last track, and enter plays it. The playback keys keep their
// meaning there. ] lists the next source from the top.
func TestTracksInModel(t *testing.T) {
	t.Parallel()

	const total = 150

	files := &designtest.TracksBrowser{
		Browser: listingBrowser(source.LocalKey, 3, 3), Err: nil, Listing: designtest.TrackListing(source.LocalKey, total),
		Queries: nil, Total: total,
	}
	server := &designtest.TracksBrowser{
		Browser: listingBrowser("server:1", 3, 3), Err: nil, Listing: designtest.TrackListing("server:1", 5), Queries: nil,
		Total: 5,
	}
	m, ctrl := tabsModel(t, layout.CompactMinWidth, layout.CompactMinHeight, files, server)

	pressAndLoad(t, m, keyRune('3'))
	require.Equal(t, tabTracks, m.view.tab)
	assert.Equal(t, []int{0}, files.Offsets())
	assert.Contains(t, plainFrame(m), "╭─ Tracks 150")

	pressAndLoad(t, m, keyRune('G'))
	assert.Equal(t, total-1, m.view.tracks.Cursor())
	assert.Equal(t, []int{0, paging.DefaultPageSize}, files.Offsets(), "the end key loads the last page")

	last := playback.ItemOf(files.Listing[total-1])

	ctrl.EXPECT().Play(mock.Anything, []playback.Item{last}, 0).Return(nil).Once()
	ctrl.EXPECT().Toggle(mock.Anything).Return(nil).Once()

	pressAndLoad(t, m, keyCode(tea.KeyEnter))
	pressAndLoad(t, m, keyCode(tea.KeySpace))

	pressAndLoad(t, m, keyRune(']'))

	assert.Equal(t, "server 1", m.view.tracks.Source())
	assert.Equal(t, 0, m.view.tracks.Cursor(), "the next source lists from the top")
	assert.Equal(t, []int{0}, server.Offsets())
	assert.Contains(t, plainFrame(m), "╭─ Tracks 5")
}

// TestTracksAddAlbum covers A in the Tracks view. It adds the album of the track under the cursor,
// as A does on a track in the Artists view. The album loads from the listed source with each item's
// place on the album. The load sets the source's status. A track that names no album adds nothing.
func TestTracksAddAlbum(t *testing.T) {
	t.Parallel()

	albums := listingBrowser(source.LocalKey, 3, 3)
	albums.tracks = designtest.TrackListing(source.LocalKey, 2)
	albums.tracks[0].Number, albums.tracks[1].Number = 1, 2

	files := &designtest.TracksBrowser{
		Browser: albums, Err: nil, Listing: designtest.TrackListing(source.LocalKey, 3), Queries: nil, Total: 3,
	}
	files.Listing[1].AlbumRef = "al-1"

	m, ctrl := tabsModel(t, layout.CompactMinWidth, layout.CompactMinHeight, files)

	pressAndLoad(t, m, keyRune('3'))
	require.Equal(t, tabTracks, m.view.tab)

	_, cmd := m.Update(keyRune('A'))
	assert.Nil(t, cmd, "the first track names no album")

	want := playback.QueueOf(albums.tracks)
	require.Equal(t, 2, want[1].TrackCount)

	ctrl.EXPECT().Add(mock.Anything, want).Return(nil).Once()

	pressAndLoad(t, m, keyRune('j'))
	pressAndLoad(t, m, keyRune('A'))

	assert.Equal(t, []string{"al-1"}, albums.refs)
	assert.Equal(t, source.StatusConnected, m.lineup.all()[0].Status)
}

// TestTrackRowZones covers the rows of the Tracks view. A click selects a track, and the wheel
// moves the cursor. A double-click plays from the track.
func TestTrackRowZones(t *testing.T) {
	t.Parallel()

	r := rigOver(t, 120, 36, &designtest.TracksBrowser{
		Browser: listingBrowser(source.LocalKey, 30, 30), Err: nil, Listing: designtest.BoardTracks(), Queries: nil,
		Total: designtest.TracksTotal,
	}, nil)

	r.clickText(t, "♪ Tracks", 0)
	r.clickText(t, "Reckoner", 0)
	assert.Equal(t, 4, r.m.view.tracks.Cursor())

	col, row := r.cellOf(t, "Reckoner", 0)
	r.wheel(t, col, row, tea.MouseWheelUp)
	assert.Equal(t, 3, r.m.view.tracks.Cursor())

	r.ctrl.EXPECT().Play(mock.Anything, mock.MatchedBy(func(items []playback.Item) bool {
		return len(items) > 0 && items[0].Title == "Glory Box"
	}), 0).Return(nil).Once()

	col, row = r.cellOf(t, "Glory Box", 0)
	r.doubleClick(t, col, row)
}

// TestFavoritesOnlyTracks covers the Tracks view's sort menu in the model, which lists its one
// order and Favorites only. Favorites only lists the source's favorite tracks alone, and the
// order lists every track again.
func TestFavoritesOnlyTracks(t *testing.T) {
	t.Parallel()

	r := newListsRig(t)

	item := playback.ItemOf(localTrack("Angel"))
	r.favor(t, favoriteTrackOf(t, &item))

	r.key(t, "3")
	r.key(t, keymap.SortMenu)
	require.True(t, r.m.view.tracks.Menu())
	assert.Contains(t, plainFrame(r.m), "│ "+caption.FavoritesOnly+" │")

	r.key(t, keymap.Down)
	r.key(t, keymap.Enter)

	assert.True(t, r.m.view.tracks.FavoritesOnly())
	assert.Contains(t, plainFrame(r.m), "Angel")
	assert.Contains(t, splitFrame(r.m)[fullTop], "sort "+caption.FavoritesOnly+" ▾")

	r.key(t, keymap.SortMenu)
	r.key(t, keymap.Up)
	r.key(t, keymap.Enter)
	assert.False(t, r.m.view.tracks.FavoritesOnly())
}
