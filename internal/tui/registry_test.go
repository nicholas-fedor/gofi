// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package tui

import (
	"context"
	"slices"
	"testing"

	tea "charm.land/bubbletea/v2"
	"github.com/rs/zerolog"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/mock"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/internal/catalog"
	"github.com/nicholas-fedor/gofi/internal/playback/queue"
	"github.com/nicholas-fedor/gofi/internal/source"
	"github.com/nicholas-fedor/gofi/internal/source/local/index"
	sourcemocks "github.com/nicholas-fedor/gofi/internal/source/mocks"
	"github.com/nicholas-fedor/gofi/internal/sourcelist"
	"github.com/nicholas-fedor/gofi/internal/tui/components/caption"
	"github.com/nicholas-fedor/gofi/internal/tui/designtest/library"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/keymap"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/layout"
	"github.com/nicholas-fedor/gofi/internal/tui/mocks"
	"github.com/nicholas-fedor/gofi/internal/tui/panel/active"
	albumsview "github.com/nicholas-fedor/gofi/internal/tui/panel/albums"
	"github.com/nicholas-fedor/gofi/internal/tui/panel/artists"
	"github.com/nicholas-fedor/gofi/internal/tui/panel/nowplaying"
	"github.com/nicholas-fedor/gofi/internal/tui/panel/tracks"
	panelview "github.com/nicholas-fedor/gofi/internal/tui/panel/view"
)

// trackSource returns a connected source with key and name that browses through browser.
func trackSource(key, name string, browser source.Browser) source.Connection {
	return withCapabilities(source.Connection{
		Browser: browser, Searcher: nil, Err: nil, Key: key, Name: name, Kind: key, Status: source.StatusConnected,
		InSearch: true,
	})
}

// listingTracks returns a browser that lists n tracks of the source with key and reports total.
func listingTracks(t *testing.T, key string, n, total int) *library.TracksBrowser {
	t.Helper()

	return &library.TracksBrowser{
		Browser: sourcemocks.NewMockBrowser(t), Err: nil, Listing: library.TrackListing(key, n), Queries: nil,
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
//   - *sourcelist.Follower: the sources it lists from.
//   - *mocks.MockControls: the controller mock.
func newPartTracks(t *testing.T, height int, liked *library.TracksBrowser, srcs ...source.Connection) (
	*tracks.State, *sourcelist.Follower, *mocks.MockControls,
) {
	t.Helper()

	follower := sourcelist.NewFollower(srcs)
	set := active.NewSources(t.Context(), follower)
	ctrl := mocks.NewMockControls(t)
	log := zerolog.Nop()

	var favs panelview.FavoriteLister
	if liked != nil {
		favs = liked
	}

	state := tracks.New(&panelview.Runtime{
		Player: ctrl,
		Lineup: set.ForTab(sourcelist.CountTracks, &log, tracks.Title),
		Call:   testCall(t),
		Load: func(
			string, uint64, func(ctx context.Context) ([]queue.Item, error),
			func(ctx context.Context, items []queue.Item) error,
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

	return state, follower, ctrl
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

	browser := &library.TracksBrowser{
		Browser: sourcemocks.NewMockBrowser(t), Err: nil, Listing: library.BoardTracks(), Queries: nil,
		Total: library.TracksTotal,
	}
	state, _, _ := newPartTracks(t, layout.PanelHeight(36), nil, trackSource(source.LocalKey, localName, browser))

	cmd := state.Open()
	require.NotNil(t, cmd)

	msg := cmd()
	if batch, ok := msg.(tea.BatchMsg); ok {
		msg = batch[0]()
	}

	follow, ok := state.Update(msg)
	require.True(t, ok)
	require.Nil(t, follow, "the rows around the cursor have loaded")

	picked, ok := state.Click(tracks.RowZone{Index: library.TracksCursor})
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
func titleOf(open panelview.TabNumber) string {
	vw := view{tabs: tabSpecs()}

	return vw.spec(open).tab.Title
}

// TestTabSpecs covers the table of tabs. It holds one entry for each tab, in the order of their
// numbers, each with a name and, once the model registered its parts, its part. The zero entry
// stands for no tab.
func TestTabSpecs(t *testing.T) {
	t.Parallel()

	m, _ := fullTestModel(t)
	specs := m.view.tabs
	require.Len(t, specs, len(panelview.AllTabs()))

	vw := &m.view

	for i, each := range panelview.AllTabs() {
		assert.Equal(t, each, specs[i].tab.Number, "the table follows the tabs' numbers")
		assert.NotEmpty(t, vw.spec(each).tab.Title)
		assert.NotNil(t, vw.spec(each).part, "tab %d has its part", each)
	}

	assert.Equal(t, panelview.TabNumber(0), vw.spec(0).tab.Number)
}

// TestTracksInModel covers the Tracks view in the model. 3 opens it on the active source's first
// page. The end key pages to the last track, and enter plays it. The playback keys keep their
// meaning there. ] lists the next source from the top.
func TestTracksInModel(t *testing.T) {
	t.Parallel()

	const total = 150

	files := &library.TracksBrowser{
		Browser: listingBrowser(source.LocalKey, 3, 3), Err: nil, Listing: library.TrackListing(source.LocalKey, total),
		Queries: nil, Total: total,
	}
	server := &library.TracksBrowser{
		Browser: listingBrowser("server:1", 3, 3), Err: nil, Listing: library.TrackListing("server:1", 5), Queries: nil,
		Total: 5,
	}
	m, ctrl := tabsModel(t, layout.CompactMinWidth, layout.CompactMinHeight, files, server)

	pressAndLoad(t, m, keyRune('3'))
	require.Equal(t, panelview.TabTracks, m.view.tab)
	assert.Equal(t, []int{0}, files.Offsets())
	assert.Contains(t, plainFrame(m), "╭─ Tracks 150")

	pressAndLoad(t, m, keyRune('G'))
	assert.Equal(t, total-1, m.view.tracks.Cursor())
	assert.Equal(t, []int{0, catalog.DefaultPageSize}, files.Offsets(), "the end key loads the last page")

	last := queue.ItemOf(files.Listing[total-1])

	ctrl.EXPECT().Play(mock.Anything, []queue.Item{last}, 0).Return(nil).Once()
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
	albums.tracks = library.TrackListing(source.LocalKey, 2)
	albums.tracks[0].Number, albums.tracks[1].Number = 1, 2

	files := &library.TracksBrowser{
		Browser: albums, Err: nil, Listing: library.TrackListing(source.LocalKey, 3), Queries: nil, Total: 3,
	}
	files.Listing[1].AlbumRef = "al-1"

	m, ctrl := tabsModel(t, layout.CompactMinWidth, layout.CompactMinHeight, files)

	pressAndLoad(t, m, keyRune('3'))
	require.Equal(t, panelview.TabTracks, m.view.tab)

	_, cmd := m.Update(keyRune('A'))
	assert.Nil(t, cmd, "the first track names no album")

	want := queue.Of(albums.tracks)
	require.Equal(t, 2, want[1].TrackCount)

	ctrl.EXPECT().Add(mock.Anything, want).Return(nil).Once()

	pressAndLoad(t, m, keyRune('j'))
	pressAndLoad(t, m, keyRune('A'))

	assert.Equal(t, []string{"al-1"}, albums.refs)
	assert.Equal(t, source.StatusConnected, m.follower.All()[0].Status)
}

// TestTrackRowZones covers the rows of the Tracks view. A click selects a track, and the wheel
// moves the cursor. A double-click plays from the track.
func TestTrackRowZones(t *testing.T) {
	t.Parallel()

	r := rigOver(t, 120, 36, &library.TracksBrowser{
		Browser: listingBrowser(source.LocalKey, 30, 30), Err: nil, Listing: library.BoardTracks(), Queries: nil,
		Total: library.TracksTotal,
	}, nil)

	r.clickText(t, "♪ Tracks", 0)
	r.clickText(t, "Reckoner", 0)
	assert.Equal(t, 4, r.m.view.tracks.Cursor())

	col, row := r.cellOf(t, "Reckoner", 0)
	r.wheel(t, col, row, tea.MouseWheelUp)
	assert.Equal(t, 3, r.m.view.tracks.Cursor())

	r.ctrl.EXPECT().Play(mock.Anything, mock.MatchedBy(func(items []queue.Item) bool {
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

	item := queue.ItemOf(localTrack("Angel"))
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

// TestArtistsAlbumOrder covers the model's Artists view listing one artist's albums in the Albums
// tab's order for them, as the active source offers it. The local files keep no play counts, so
// most played lists as the most recently added.
func TestArtistsAlbumOrder(t *testing.T) {
	t.Parallel()

	files := library.ArtistsBoard()
	m, _ := tabsModel(t, layout.FullMinWidth, 36, files)

	editSource(m, 0, func(src *source.Connection) { src.Sorts = index.AlbumSorts() })
	m.view.albums.Show()

	// artistOrder chooses the order of one artist's albums on the Albums tab.
	artistOrder := func(order catalog.AlbumSort) {
		m.view.albums.Filter(albumsview.Artist{Ref: "ar-1", Name: "ar-1"})
		m.view.albums.SortBy(order)
		m.view.albums.Filter(albumsview.Artist{Ref: "", Name: ""})
	}

	artistOrder(catalog.SortName)
	pressAndLoad(t, m, keyRune('1'))
	pressAndLoad(t, m, keyCode(tea.KeyDown))
	require.NotEmpty(t, files.AlbumQueries)
	assert.Equal(t, catalog.SortName, files.AlbumQueries[len(files.AlbumQueries)-1].Sort)

	// A new order starts a new generation, which lists the artists again.
	artistOrder(catalog.SortPlays)
	drain(t, m, m.view.artists.Open())
	pressAndLoad(t, m, keyCode(tea.KeyDown))
	assert.Equal(t, catalog.SortAdded, files.AlbumQueries[len(files.AlbumQueries)-1].Sort,
		"the local files keep no play counts")
}

// TestArtistsInModel covers the Artists view in the model:
//   - 1 opens it on the active source's artists.
//   - the arrows move between its columns rather than seek.
//   - enter on a track plays its album from it.
//   - ], ctrl+r and a source menu choice list the new generation from the top.
func TestArtistsInModel(t *testing.T) {
	t.Parallel()

	files, server := library.ArtistsBoard(), library.ArtistsBoard()
	m, ctrl := tabsModel(t, layout.FullMinWidth, 36, files, server)

	pressAndLoad(t, m, keyRune('1'))
	require.Equal(t, panelview.TabArtists, m.view.tab)

	assert.Len(t, slices.Collect(m.view.artists.Artists()), catalog.DefaultPageSize)
	assert.Contains(t, plainFrame(m), "╭─ Artists 336")

	// The mock expects no seek, so an arrow that seeks fails the test.
	pressAndLoad(t, m, keyCode(tea.KeyLeft))

	for range library.ArtistsArtistRow {
		pressAndLoad(t, m, keyCode(tea.KeyDown))
	}

	assert.Equal(t, []string{titleOf(panelview.TabArtists), "Massive Attack"}, crumbsOf(&m.view))

	for _, key := range []tea.KeyPressMsg{keyCode(tea.KeyRight), keyRune('j'), keyRune('j'), keyCode(tea.KeyRight)} {
		pressAndLoad(t, m, key)
	}

	require.Equal(t, artists.PaneTracks, m.view.artists.Focus())

	ctrl.EXPECT().Play(mock.Anything, queue.Of(library.MezzanineTracks()), 1).Return(nil).Once()

	pressAndLoad(t, m, keyRune('j'))
	pressAndLoad(t, m, keyCode(tea.KeyEnter))

	// steps lists each source key with the source the view lists after it and its browser.
	steps := []struct {
		browser *library.ArtistsBrowser
		keys    []tea.KeyPressMsg
		name    string
	}{
		{keys: []tea.KeyPressMsg{keyRune(']')}, name: "server 1", browser: server},
		{keys: []tea.KeyPressMsg{ctrlKey('r')}, name: "server 1", browser: server},
		{keys: []tea.KeyPressMsg{ctrlKey('s'), keyRune('k'), keyCode(tea.KeyEnter)}, name: localName, browser: files},
	}

	for _, step := range steps {
		_, before := m.lineup.Generation()
		asked := len(step.browser.ArtistQueries)

		for _, key := range step.keys {
			pressAndLoad(t, m, key)
		}

		_, gen := m.lineup.Generation()

		assert.Greater(t, gen, before, "the key starts a new generation")
		assert.Greater(t, len(step.browser.ArtistQueries), asked, "the view lists the new generation")
		assert.Equal(t, step.name, m.view.artists.Source())
		assert.Equal(t, artists.PaneArtists, m.view.artists.Focus(), "the view starts from the top")
		assert.Equal(t, 0, m.view.artists.Cursor(artists.PaneArtists), "the view starts from the top")
		assert.Len(t, slices.Collect(m.view.artists.Artists()), catalog.DefaultPageSize)
	}
}

// TestArtistsRowZones covers the columns of the Artists view:
//   - a click on an artist selects it and lists its albums.
//   - a click on an album moves the focus there and lists its tracks.
//   - the wheel moves the cursor of the column under it.
//   - a double-click on a track plays the album from it.
func TestArtistsRowZones(t *testing.T) {
	t.Parallel()

	r := rigOver(t, 120, 36, library.ArtistsBoard(), nil)
	view := r.m.view.artists

	r.clickText(t, "♫ Artists", 0)
	r.clickText(t, "Massive Attack", 0)
	assert.Equal(t, library.ArtistsArtistRow, view.Cursor(artists.PaneArtists))
	assert.Equal(t, artists.PaneArtists, view.Focus())

	r.clickText(t, "Mezzanine", 0)
	assert.Equal(t, library.ArtistsAlbumRow, view.Cursor(artists.PaneAlbums))
	assert.Equal(t, artists.PaneAlbums, view.Focus())

	col, row := r.cellOf(t, "Air", 0)
	r.wheel(t, col, row, tea.MouseWheelDown)
	assert.Equal(t, artists.PaneArtists, view.Focus(), "the wheel moves the focus to its column")
	assert.Equal(t, library.ArtistsArtistRow+1, view.Cursor(artists.PaneArtists))

	col, row = r.cellOf(t, "Massive Attack", 0)
	r.click(t, col, row)
	r.clickText(t, "Mezzanine", 0)

	r.ctrl.EXPECT().Play(mock.Anything, mock.AnythingOfType("[]queue.Item"), 2).Return(nil).Once()

	col, row = r.cellOf(t, "Teardrop", 0)
	r.doubleClick(t, col, row)
	assert.Equal(t, artists.PaneTracks, view.Focus())
}

// TestCountKind covers what the sidebar counts in each view: the kind each library view lists,
// albums in the views that list no one kind, and albums while a view shows in the open one's
// place.
func TestCountKind(t *testing.T) {
	t.Parallel()

	// tests lists a view with what it counts.
	tests := []struct {
		name     string
		open     panelview.TabNumber
		covered  func(vw *view)
		expected sourcelist.CountKind
	}{
		{name: "artists", open: panelview.TabArtists, expected: sourcelist.CountArtists},
		{name: "albums", open: panelview.TabAlbums, expected: sourcelist.CountAlbums},
		{name: "tracks", open: panelview.TabTracks, expected: sourcelist.CountTracks},
		{name: "playlists", open: panelview.TabPlaylists, expected: sourcelist.CountPlaylists},
		{name: "queue", open: panelview.TabQueue, expected: sourcelist.CountAlbums},
		{name: "radio", open: panelview.TabRadio, expected: sourcelist.CountAlbums},
		{name: "sources", open: panelview.TabSources, expected: sourcelist.CountAlbums},
		{name: "search", open: panelview.TabArtists, covered: func(vw *view) { vw.search = shownSearch(t) }, expected: sourcelist.CountAlbums},
		{name: "now playing", open: panelview.TabTracks, covered: func(vw *view) {
			vw.nowPlaying = nowplaying.New(nil, nowplaying.Deps{})
			vw.nowPlaying.Show()
		}, expected: sourcelist.CountAlbums},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			vw := designView(t, "albums-120x36-playing")
			vw.tab = tt.open

			if tt.covered != nil {
				tt.covered(&vw)
			}

			assert.Equal(t, tt.expected, vw.countKind())
		})
	}
}
