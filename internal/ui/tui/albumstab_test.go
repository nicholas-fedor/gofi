// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package tui

import (
	"fmt"
	"slices"
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/mock"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/internal/library/favorites"
	"github.com/nicholas-fedor/gofi/internal/media"
	"github.com/nicholas-fedor/gofi/internal/playback"
	"github.com/nicholas-fedor/gofi/internal/source"
	"github.com/nicholas-fedor/gofi/internal/ui/caption"
	"github.com/nicholas-fedor/gofi/internal/ui/theme"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/canvas"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/designtest"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/keymap"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/layout"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/marks"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/mocks"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/paging"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/style"
	albumsview "github.com/nicholas-fedor/gofi/internal/ui/tui/view/albums"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/widget/detail"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/widget/grid"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/widget/table"
)

// TestAlbumsSourceSet covers the lineup as the Albums view lists under it: its generation, a
// new one, the status an outcome gives a source, and a source's album count.
func TestAlbumsSourceSet(t *testing.T) {
	t.Parallel()

	m, _ := browsingModel(t, listingBrowser(source.LocalKey, 3, 3))
	set := viewLineup{lineup: m.lineup, kind: kindAlbums}

	_, gen := set.Generation()
	set.Bump()

	_, after := set.Generation()
	assert.Equal(t, gen+1, after)

	set.Report(after, source.LocalKey, nil)
	set.Tallied(source.LocalKey, 3)

	src, ok := m.lineup.active()
	require.True(t, ok)
	assert.Equal(t, source.StatusConnected, src.Status)

	count, counted := m.lineup.total(source.LocalKey)
	assert.True(t, counted)
	assert.Equal(t, 3, count)
}

// TestAlbumsKey covers the keys of the Albums tab in the model. The sort menu key opens the
// part's sort menu. esc leaves an artist's albums through the TUI, or does nothing on every album.
func TestAlbumsKey(t *testing.T) {
	t.Parallel()

	m, _ := tabsModel(t, 80, 24, listingBrowser(source.LocalKey, 30, 30))

	pressAndLoad(t, m, ctrlKey('o'))
	assert.True(t, m.view.albums.Menu())

	pressAndLoad(t, m, keyCode(tea.KeyEscape))
	assert.False(t, m.view.albums.Menu())

	m.view.albums.Filter(albumsview.Artist{Ref: "ar-1", Name: "Air"})

	pressAndLoad(t, m, keyCode(tea.KeyEscape))
	assert.Empty(t, m.view.albums.Artist().Ref, "esc leaves the artist's albums")
}

// TestAlbumsPointer covers the clicks, double-clicks and wheel steps the pointer hands the Albums
// view, which takes its own zones and leaves the others.
func TestAlbumsPointer(t *testing.T) {
	t.Parallel()

	m, _ := tabsModel(t, 80, 24, listingBrowser(source.LocalKey, 30, 30))

	_, ok := m.viewClick(albumsview.RowZone{Index: 3})
	assert.True(t, ok)
	assert.Equal(t, 3, m.view.albums.Cursor())

	_, ok = m.viewScroll(albumsview.RowZone{Index: 3}, keymap.Down)
	assert.True(t, ok)
	assert.Equal(t, 4, m.view.albums.Cursor())

	_, ok = m.viewDoubleClick(albumsview.RowZone{Index: 1})
	assert.True(t, ok)
	assert.Equal(t, 1, m.view.albums.Cursor())

	for _, act := range []func(tag any) (tea.Cmd, bool){m.viewClick, m.viewDoubleClick} {
		_, ok = act("other")
		assert.False(t, ok)
	}

	_, ok = m.viewScroll("other", keymap.Down)
	assert.False(t, ok)
}

// TestAlbumGridInModel covers the grid in the model:
//   - each window size fits it to the main panel.
//   - v shows it.
//   - the arrows move between its cards rather than seek.
//   - enter opens the album under the cursor as the list does.
//   - the album detail keeps v from the grid.
//   - a tab key closes the detail back to the grid.
//   - shift and an arrow still seek.
//   - v goes back to the list.
func TestAlbumGridInModel(t *testing.T) {
	t.Parallel()

	m, ctrl, _ := newCompactModel(t)

	// sizes lists each window size with the cards that fit its main panel.
	sizes := []struct {
		width, height int
		cols, rows    int
	}{
		{width: layout.FullMinWidth, height: 36, cols: 5, rows: 2},
		{width: 200, height: 50, cols: 7, rows: 3},
		{width: layout.CompactMinWidth, height: layout.CompactMinHeight, cols: 4, rows: 1},
	}

	for _, tt := range sizes {
		_, cmd := m.Update(tea.WindowSizeMsg{Width: tt.width, Height: tt.height})
		drain(t, m, cmd)

		cols, rows := m.view.albums.GridSize()
		assert.Equal(t, [2]int{tt.cols, tt.rows}, [2]int{cols, rows}, "%dx%d", tt.width, tt.height)
	}

	pressAndLoad(t, m, keyRune('v'))
	require.True(t, m.view.albums.GridOn())
	assert.Contains(t, plainFrame(m), "▦ Grid")

	// The mock expects no seek, so an arrow that seeks fails the test.
	pressAndLoad(t, m, keyCode(tea.KeyRight))
	assert.Equal(t, 1, m.view.albums.Cursor())

	pressAndLoad(t, m, keyCode(tea.KeyEnter))
	require.True(t, detailShows(&m.view))
	assert.Equal(t, "Dummy", openedAlbum(&m.view).Title)

	pressAndLoad(t, m, keyRune('v'))
	assert.True(t, m.view.albums.GridOn(), "the album detail keeps v from the grid")

	pressAndLoad(t, m, keyRune('2'))
	assert.False(t, detailShows(&m.view))
	assert.True(t, m.view.albums.GridOn(), "the Albums tab goes back to the grid")

	ctrl.EXPECT().Seek(mock.Anything, mock.Anything).Return(nil).Once()

	pressAndLoad(t, m, tea.KeyPressMsg{Code: tea.KeyRight, Mod: tea.ModShift})

	pressAndLoad(t, m, keyRune('v'))
	assert.False(t, m.view.albums.GridOn())
	assert.Equal(t, 1, m.view.albums.Cursor(), "the list keeps the grid's album")
}

// TestGridCardZones covers the cards of the Albums grid at both layouts. A click selects a card,
// and a double-click opens its album. The wheel moves a card row.
func TestGridCardZones(t *testing.T) {
	t.Parallel()

	for _, size := range [][2]int{{120, 36}, {80, 24}} {
		r := newMouseRig(t, size[0], size[1])
		r.clickText(t, "▦ Grid", 0)

		col, row := r.cellOf(t, "Moon Safari", 0)
		// A card's title sits below the outline and the art.
		r.click(t, col, row-grid.CardTile().Rows)
		assert.Equal(t, 2, r.m.view.albums.Cursor(), "a click on the art selects, %dx%d", size[0], size[1])

		r.wheel(t, col, row, tea.MouseWheelDown)

		cols, _ := r.m.view.albums.GridSize()
		assert.Equal(t, 2+cols, r.m.view.albums.Cursor(), "the wheel moves a card row")

		col, row = r.cellOfTag(t, albumsview.CardZone{Index: r.m.view.albums.Cursor()})
		r.wheel(t, col, row, tea.MouseWheelUp)
		assert.Equal(t, 2, r.m.view.albums.Cursor())

		col, row = r.cellOf(t, "Dummy", 0)
		r.doubleClick(t, col, row)
		require.True(t, detailShows(&r.m.view))
		assert.Equal(t, "Dummy", openedAlbum(&r.m.view).Title)
	}
}

// TestDrawAlbumGridSourceMenu covers the source menu hanging over the grid while it is open, as
// it does over the list.
func TestDrawAlbumGridSourceMenu(t *testing.T) {
	t.Parallel()

	vw := designView(t, "albums-120x36-source-menu.txt")
	cmd, ok := vw.albums.Key(keymap.ViewToggle, "")
	require.True(t, ok)
	settleAlbums(t, vw.albums, cmd)

	st := designtest.HistoryState()
	plain := render(layout.FullMinWidth, 36, &st, &vw, designtest.Palette(t)).Plain()

	for _, entry := range designMenu() {
		assert.Contains(t, plain, entry.Name)
	}
}

// TestNoAlbumsRow covers a source whose listing holds no albums: the list and the grid show one
// row in text-dim that says so, in place of a blank table.
func TestNoAlbumsRow(t *testing.T) {
	t.Parallel()

	m, _ := tabsModel(t, 120, 36, listingBrowser("local", 0, 0))
	frame := render(m.width, m.height, &m.state, &m.view, &m.palette)
	rows := strings.Split(frame.Plain(), "\n")

	at := strings.Index(rows[4], "No albums yet")
	require.GreaterOrEqual(t, at, 0, rows[4])
	assert.Equal(t, m.palette.Style(theme.TextDim, theme.Background, false),
		frame.StyleAt(canvas.Width(rows[4][:at]), 4), "the row is dim")

	pressAndLoad(t, m, keyRune('v'))
	assert.Contains(t, plainFrame(m), "No albums yet", "the grid says so too")
}

// detailModel builds a 120x36 model over the board's local albums and a server, with the local
// files listing Mezzanine's tracks for any album and its first page loaded.
//
// Parameters:
//   - t: the test.
//
// Returns:
//   - *Model: the model.
//   - *mocks.MockControls: the controller mock, for setting expectations.
//   - *fakeBrowser: the local files' browser.
func detailModel(t *testing.T) (*Model, *mocks.MockControls, *fakeBrowser) {
	t.Helper()

	files := listingBrowser(source.LocalKey, 0, designtest.AlbumsCount)
	files.listing = designtest.BoardAlbums()
	files.tracks = designtest.DetailTracks()

	m, ctrl := browsingModel(t, files, listingBrowser("server:1", 30, 30))
	drain(t, m, send(m, tea.WindowSizeMsg{Width: 120, Height: 36}))

	return m, ctrl, files
}

// TestAlbumDetailInModel covers the album detail in the model:
//   - enter on an album opens it under the breadcrumb Albums › title and loads its tracks.
//   - enter plays from the track under the cursor.
//   - a adds that track and A the whole album.
//   - esc goes back to the album list where it was.
func TestAlbumDetailInModel(t *testing.T) {
	t.Parallel()

	m, ctrl, files := detailModel(t)
	items := playback.QueueOf(designtest.DetailTracks())

	mock.InOrder(
		ctrl.EXPECT().Play(mock.Anything, items, 1).Return(nil).Once(),
		ctrl.EXPECT().Add(mock.Anything, items[1:2]).Return(nil).Once(),
		ctrl.EXPECT().Add(mock.Anything, items).Return(nil).Once(),
	)

	pressAndLoad(t, m, keyRune('j'))
	pressAndLoad(t, m, keyCode(tea.KeyEnter))

	require.True(t, detailShows(&m.view))
	assert.Equal(t, []string{"1"}, files.refs, "the detail loads Dummy, the album under the cursor")

	rows := splitFrame(m)
	assert.Contains(t, rows[0], "gofi › Albums › Dummy")
	assert.Contains(t, rows[fullTop], "╭─ Dummy ─")
	assert.Contains(t, plainFrame(m), "Dissolved Girl")

	for _, key := range []tea.KeyPressMsg{keyRune('j'), keyCode(tea.KeyEnter), keyRune('a'), keyRune('A')} {
		assert.Nil(t, press(t, m, key), key.String())
	}

	pressAndLoad(t, m, keyCode(tea.KeyEscape))
	assert.False(t, detailShows(&m.view))
	assert.Equal(t, 1, m.view.albums.Cursor(), "the list keeps its cursor")
	assert.Contains(t, splitFrame(m)[0], "gofi › Albums ")
}

// TestAlbumDetailCloses covers the album detail closing on a tab key, the Albums key included. It
// also closes on a source switch, which drops its late tracks too. The keys of the album list, such
// as the source menu key, wait for it to close.
func TestAlbumDetailCloses(t *testing.T) {
	t.Parallel()

	m, _, _ := detailModel(t)

	open := func() {
		t.Helper()

		drain(t, m, openDetail(t, m))
		require.True(t, detailShows(&m.view))
	}

	open()
	pressAndLoad(t, m, tabPress(tabQueue))
	assert.False(t, detailShows(&m.view), "another view closes the detail")

	pressAndLoad(t, m, keyRune('2'))
	open()
	pressAndLoad(t, m, keyRune('2'))
	assert.False(t, detailShows(&m.view), "the Albums key goes back to the list")

	open()
	pressAndLoad(t, m, ctrlKey('s'))
	assert.False(t, m.view.albums.Menu(), "the source menu waits for the detail to close")

	_, late := m.Update(keyCode(tea.KeyEnter))
	require.NotNil(t, late)
	drain(t, m, send(m, keyCode(tea.KeyEscape)))

	late = openDetail(t, m)
	pressAndLoad(t, m, keyRune(']'))
	assert.False(t, detailShows(&m.view), "a source switch closes the detail")
	assert.Equal(t, "server 1", m.view.albums.Source())

	m.Update(late())
	assert.False(t, detailShows(&m.view), "the late tracks open nothing")
}

// TestAlbumDetailRefresh covers ctrl+r while the detail shows: the source's listing and the
// album's tracks load again in a new generation, and an answer from the old one is dropped.
func TestAlbumDetailRefresh(t *testing.T) {
	t.Parallel()

	m, _, files := detailModel(t)

	stale := openDetail(t, m)
	require.NotNil(t, stale)

	_, gen := m.lineup.generation()

	pressAndLoad(t, m, ctrlKey('r'))

	_, after := m.lineup.generation()
	assert.Greater(t, after, gen)
	assert.Equal(t, []string{"0"}, files.refs, "the refresh loads the album again")

	_, loaded := m.view.albums.Focused()
	assert.True(t, loaded)

	files.err = errRefused
	m.Update(stale())

	_, loaded = m.view.albums.Focused()
	assert.True(t, loaded, "the old generation's answer is dropped")
	assert.NotContains(t, plainFrame(m), table.FailedCopy)
}

// TestAlbumDetailReports covers the tracks the detail loads setting the status of their source,
// with a failure marking it offline and showing the failure row.
func TestAlbumDetailReports(t *testing.T) {
	t.Parallel()

	m, _, files := detailModel(t)
	files.err = errRefused

	pressAndLoad(t, m, keyCode(tea.KeyEnter))

	src, ok := m.lineup.active()
	require.True(t, ok)
	assert.Equal(t, source.StatusOffline, src.Status)
	assert.Contains(t, plainFrame(m), style.GlyphFailed+table.FailedCopy)
}

// openDetail presses enter on the Albums tab, which opens the album detail of the album under the
// cursor, without loading the album's tracks.
//
// Parameters:
//   - t: the test.
//   - m: the model.
//
// Returns:
//   - tea.Cmd: the command that loads the tracks.
func openDetail(t *testing.T, m *Model) tea.Cmd {
	t.Helper()

	open := send(m, keyCode(tea.KeyEnter))
	require.NotNil(t, open, "enter opens the album detail")
	require.True(t, detailShows(&m.view))

	return open
}

// detailShows reports whether the Albums view shows its album detail.
func detailShows(vw *view) bool {
	_, ok := vw.albums.Detail()

	return ok
}

// openedAlbum returns the album the Albums view's detail shows.
func openedAlbum(vw *view) media.Album {
	album, _ := vw.albums.Detail()

	return album
}

// detailCursor returns the place of the track under the album detail's cursor.
func detailCursor(vw *view) int {
	row, _ := vw.albums.Focused()

	return slices.IndexFunc(vw.albums.DetailTracks(), func(track media.Track) bool { return track.Ref == row.Track.Ref })
}

// detailBoardState returns the Albums view with the album detail as the album detail board shows
// it: the album's tracks loaded and the cursor on Man Next Door.
//
// Parameters:
//   - t: the test.
//
// Returns:
//   - *albumsview.State: the view.
func detailBoardState(t *testing.T) *albumsview.State {
	t.Helper()

	album := designtest.DetailAlbum()
	s := loadedAlbumDetail(t, &album, designtest.DetailTracks(), designtest.DetailPanel().Height)

	_, ok := s.Click(detail.RowZone{Index: designtest.DetailCursor})
	require.True(t, ok)

	return s
}

// loadedAlbumDetail returns the Albums view of an album's source with the album's detail open and
// its tracks landed, in a panel of a height, with the cursor on the first track.
//
// Parameters:
//   - t: the test.
//   - album: the album.
//   - tracks: its tracks.
//   - height: the panel's height, including its border.
//
// Returns:
//   - *albumsview.State: the view.
func loadedAlbumDetail(t *testing.T, album *media.Album, tracks []media.Track, height int) *albumsview.State {
	t.Helper()

	files := &designtest.AlbumsBrowser{Tracks: tracks}
	s := newBoardAlbums(t, &source.Connection{Browser: files, Key: album.Source, Name: localName}, layout.FullMinWidth, 36)

	s.Resize(layout.Rect{Col: 0, Row: 0, Width: layout.FullMinWidth - layout.SidebarWidth, Height: height})
	settleAlbums(t, s, s.OpenDetail(album))

	_, ok := s.Focused()
	require.Equal(t, len(tracks) > 0, ok, "the tracks have landed")

	return s
}

// TestAlbumDetailMarks covers the album detail drawn with the marks: the album's title and each
// favorite track take the favorite's mark.
func TestAlbumDetailMarks(t *testing.T) {
	t.Parallel()

	pal := designtest.Palette(t)
	panel := designtest.DetailPanel()
	vw := view{tabs: tabSpecs(), albums: detailBoardState(t), marks: marks.New()}
	album := designtest.DetailAlbum()
	track := designtest.DetailTracks()[0]

	vw.marks.Set(favorites.AlbumKey(&album), true)
	vw.marks.Set(favorites.TrackKey(track.Source, track.Ref), true)

	cv := canvas.New(140, 40, pal.Base)
	st := playback.State{}

	vw.albums.Draw(cv, &panel, vw.frame(&st), pal)

	rows := strings.Split(cv.Plain(), "\n")
	assert.Contains(t, rows[panel.Row+2], "Mezzanine "+style.GlyphFavorite)
	assert.Contains(t, rows[panel.Row+13], style.EdgeVertical+style.GlyphFavorite+"  1  Angel")
}

// TestDetailButtons covers the album detail's buttons:
//   - Play plays the album from its first track.
//   - Shuffle turns shuffle on and then does the same.
//   - Add to queue adds the album.
//   - the back hint goes back to the album list.
func TestDetailButtons(t *testing.T) {
	t.Parallel()

	r := newMouseRig(t, 120, 36)
	col, row := r.cellOf(t, "Mezzanine", 0)

	r.doubleClick(t, col, row)
	require.True(t, detailShows(&r.m.view))
	r.clickText(t, "Teardrop", 0)

	album := mock.MatchedBy(func(items []playback.Item) bool { return len(items) == len(designtest.DetailTracks()) })

	mock.InOrder(
		r.ctrl.EXPECT().Play(mock.Anything, album, 0).Return(nil).Once(),
		r.ctrl.EXPECT().SetShuffle(mock.Anything, true).Return(nil).Once(),
		r.ctrl.EXPECT().Play(mock.Anything, album, 0).Return(nil).Once(),
		r.ctrl.EXPECT().Add(mock.Anything, album).Return(nil).Once(),
	)

	r.clickText(t, style.GlyphPlay+" Play", 0)
	r.clickText(t, style.GlyphShuffle+" Shuffle", 0)
	r.clickText(t, "+ Add to queue", 0)

	r.clickText(t, detail.BackHint, 0)
	assert.False(t, detailShows(&r.m.view))
}

// TestDetailButtonsBeforeTracks covers the buttons while the tracks have not loaded, which do
// nothing.
func TestDetailButtonsBeforeTracks(t *testing.T) {
	t.Parallel()

	r := newMouseRig(t, 120, 36)
	r.local.tracks = nil

	col, row := r.cellOf(t, "Mezzanine", 0)
	r.doubleClick(t, col, row)
	require.True(t, detailShows(&r.m.view))

	for _, button := range []string{style.GlyphPlay + " Play", style.GlyphShuffle + " Shuffle", "+ Add to queue"} {
		col, row = r.cellOf(t, button, 0)
		assert.Nil(t, send(r.m, tea.MouseClickMsg{X: col, Y: row, Button: tea.MouseLeft, Mod: 0}), button)
	}
}

// TestDetailRowZones covers the tracks of the album detail. A click selects a track, and the wheel
// moves the cursor. A double-click plays the album from the track.
func TestDetailRowZones(t *testing.T) {
	t.Parallel()

	r := newMouseRig(t, 120, 36)
	col, row := r.cellOf(t, "Mezzanine", 0)

	r.doubleClick(t, col, row)
	require.True(t, detailShows(&r.m.view))

	r.clickText(t, "Teardrop", 0)
	assert.Equal(t, 2, detailCursor(&r.m.view))

	col, row = r.cellOf(t, "Teardrop", 0)
	r.wheel(t, col, row, tea.MouseWheelDown)
	assert.Equal(t, 3, detailCursor(&r.m.view))

	r.ctrl.EXPECT().Play(mock.Anything, mock.AnythingOfType("[]playback.Item"), 1).Return(nil).Once()

	col, row = r.cellOf(t, "Risingson", 0)
	r.doubleClick(t, col, row)
	assert.Equal(t, 1, detailCursor(&r.m.view))
}

// TestAlbumDetailKeys covers the keys of the album detail the marks ask about: the album's own and
// its tracks', and none while no detail shows.
func TestAlbumDetailKeys(t *testing.T) {
	t.Parallel()

	album := designtest.DetailAlbum()
	tracks := designtest.DetailTracks()
	want := make([]favorites.Key, 0, 1+len(tracks))
	want = append(want, favorites.AlbumKey(&album))

	for i := range tracks {
		want = append(want, favorites.TrackKey(tracks[i].Source, tracks[i].Ref))
	}

	s := detailBoardState(t)
	assert.Equal(t, want, albumDetailKeys(nil, s))

	s.CloseDetail()
	assert.Nil(t, albumDetailKeys(nil, s))
}

// splitFrame returns the rows of the model's frame as plain text.
//
// Parameters:
//   - m: the model.
//
// Returns:
//   - []string: the rows.
func splitFrame(m *Model) []string {
	return strings.Split(plainFrame(m), "\n")
}

// TestRandomSampleTotal covers the window holding a random listing. A later offset returns an empty
// page with an unknown total. That page never moves the total the sample at offset 0 reports,
// whichever lands first.
func TestRandomSampleTotal(t *testing.T) {
	t.Parallel()

	for _, order := range [][]int{{0, 1}, {1, 0}} {
		t.Run(fmt.Sprint(order), func(t *testing.T) {
			t.Parallel()

			win := paging.NewWindow[int](paging.DefaultPageSize)
			pages := map[int]media.Page[int]{
				0: sourcePage(0, paging.DefaultPageSize, paging.DefaultPageSize),
				1: {Items: []int{}, Total: media.TotalUnknown},
			}

			for _, index := range order {
				deliver(win, index, pages[index])
			}

			length, more := win.Length()
			assert.Equal(t, paging.DefaultPageSize, length)
			assert.False(t, more)
		})
	}
}

// TestFavoritesOnlyAlbums covers Favorites only in the Albums tab's sort menu. Below a rule, it
// lists the active source's favorite albums alone. The sort picker names it, and the count counts
// those albums. An order chosen again lists every album.
func TestFavoritesOnlyAlbums(t *testing.T) {
	t.Parallel()

	r := newListsRig(t)
	r.favor(t, favorites.FromAlbum(&r.files.listing[3]))

	r.key(t, keymap.SortMenu)
	require.True(t, r.m.view.albums.Menu())
	assert.Contains(t, plainFrame(r.m), "│ "+caption.FavoritesOnly+" │")

	for range r.m.view.albums.Orders() {
		r.key(t, keymap.Down)
	}

	r.key(t, keymap.Enter)

	rows := splitFrame(r.m)
	assert.Contains(t, rows[fullTop], "╭─ Albums 1 ")
	assert.Contains(t, rows[fullTop], "sort "+caption.FavoritesOnly+" ▾")
	assert.Contains(t, rows[fullTop+3], "* "+r.files.listing[3].Title)

	_, gen := r.m.lineup.generation()

	r.key(t, keymap.SortMenu)
	r.key(t, keymap.Enter)

	_, same := r.m.lineup.generation()
	assert.Equal(t, gen, same, "the menu opens on Favorites only, which lists the favorites already")

	r.key(t, keymap.SortMenu)
	r.key(t, keymap.Up)
	r.key(t, keymap.Enter)
	assert.False(t, r.m.view.albums.FavoritesOnly())
	assert.Contains(t, splitFrame(r.m)[fullTop], "╭─ Albums 1,046 ")
}

// TestSourceMenuFrame covers the open menu at 80x24 drawing over the album rows under it and
// leaving the rest of the frame as the closed menu draws it.
func TestSourceMenuFrame(t *testing.T) {
	t.Parallel()

	st := designtest.State()
	vw := designView(t, "albums-80x24-source-menu.txt")
	openRows := strings.Split(render(80, 24, &st, &vw, designtest.Palette(t)).Plain(), "\n")

	_, ok := vw.albums.Key(keymap.Esc, "")
	require.True(t, ok)

	closedRows := strings.Split(render(80, 24, &st, &vw, designtest.Palette(t)).Plain(), "\n")

	for row := range openRows {
		if row >= 3 && row <= 8 {
			assert.NotEqual(t, closedRows[row], openRows[row], "row %d holds the menu", row)

			continue
		}

		assert.Equal(t, closedRows[row], openRows[row], "row %d", row)
	}

	assert.Contains(t, closedRows[5], "Massive Attack                1998")
}
