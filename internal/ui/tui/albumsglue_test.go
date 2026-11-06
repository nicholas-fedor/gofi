// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package tui

import (
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/mock"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/internal/library/favorites"
	"github.com/nicholas-fedor/gofi/internal/source"
	"github.com/nicholas-fedor/gofi/internal/source/local"
	"github.com/nicholas-fedor/gofi/internal/ui/caption"
	"github.com/nicholas-fedor/gofi/internal/ui/theme"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/canvas"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/designtest"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/keymap"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/layout"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/style"
	albumsview "github.com/nicholas-fedor/gofi/internal/ui/tui/view/albums"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/widget/detail"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/widget/grid"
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

// TestAlbumsSource covers the active source as the Albums view lists it, and no source.
func TestAlbumsSource(t *testing.T) {
	t.Parallel()

	files := listingBrowser(source.LocalKey, 3, 3)
	m, _ := browsingModel(t, files)
	m.lineup.list[0].Sorts = local.AlbumSorts()

	assert.Equal(t, &albumsview.Source{Browser: files, Key: source.LocalKey, Name: localName, Sorts: local.AlbumSorts()},
		m.albumsSource())

	none, _ := browsingModel(t)
	assert.Nil(t, none.albumsSource())
}

// TestAlbumsKey covers the keys of the Albums tab that the glue takes before the view. The sort
// menu key opens the sort menu. esc leaves an artist's albums, or does nothing on every album.
func TestAlbumsKey(t *testing.T) {
	t.Parallel()

	m, _ := tabsModel(t, 80, 24, listingBrowser(source.LocalKey, 30, 30))

	assert.Nil(t, m.albumsKey(keymap.Esc), "every album lists already")
	assert.Nil(t, m.albumsKey(keymap.SortMenu))
	assert.True(t, m.view.sort.open)

	m.view.sort.open = false
	m.view.albums.Filter(albumsview.Artist{Ref: "ar-1", Name: "Air"})

	m.albumsKey(keymap.Esc)
	assert.Empty(t, m.view.albums.Artist().Ref, "esc leaves the artist's albums")
}

// TestAlbumsMsg covers the Albums view's request to open an album's detail. The request opens it on
// the active source and is dropped while there is none. The test also covers the messages that are
// not the view's.
func TestAlbumsMsg(t *testing.T) {
	t.Parallel()

	files := listingBrowser(source.LocalKey, 30, 30)
	files.tracks = designtest.DetailTracks()
	m, _ := tabsModel(t, 80, 24, files)

	album := files.listing[4]
	cmd, ok := m.albumsMsg(albumsview.OpenMsg{Album: album})
	require.True(t, ok)
	require.NotNil(t, m.view.detail)
	assert.Equal(t, album, m.view.detail.Album())
	drain(t, m, cmd)

	none, _ := browsingModel(t)
	cmd, ok = none.albumsMsg(albumsview.OpenMsg{Album: album})
	assert.True(t, ok)
	assert.Nil(t, cmd)
	assert.Nil(t, none.view.detail)

	_, ok = m.albumsMsg(tracksMsg{})
	assert.False(t, ok)
}

// TestAlbumsActionRow covers the row the favorite and add to playlist keys act on in the Albums
// tab: the album under the cursor, or the track under the album detail's cursor while it shows.
func TestAlbumsActionRow(t *testing.T) {
	t.Parallel()

	vw := view{tabs: tabSpecs(), albums: localBoardAlbums(t, layout.FullMinWidth, 36)}

	row, ok := albumsActionRow(&vw)
	require.True(t, ok)
	assert.Equal(t, favorites.KindAlbum, row.Kind)
	assert.Equal(t, "Moon Safari", row.Album.Title)

	vw.detail = detailBoardState(t)

	row, ok = albumsActionRow(&vw)
	require.True(t, ok)
	assert.Equal(t, favorites.KindTrack, row.Kind)
	assert.Equal(t, "Man Next Door", row.Track.Title)
}

// TestAlbumsMenus covers the pickers of the Albums panel: the order in use, Favorites only while it
// lists the favorites alone, and the sort picker in the accent while the sort menu is open.
func TestAlbumsMenus(t *testing.T) {
	t.Parallel()

	pal := designtest.Palette(t)
	vw := designView(t, "albums-120x36-playing.txt")

	menus := albumsMenus(&vw, layout.FullMinWidth-layout.SidebarWidth, pal)
	require.Len(t, menus, 5)
	assert.Equal(t, "Recently added"+style.MenuArrow, menus[4].Text)

	vw.sort.open = true
	assert.Equal(t, pal.Style(theme.Accent, theme.Background, false), albumsMenus(&vw, 80, pal)[2].Style)

	settleAlbums(t, vw.albums, vw.albums.ListFavorites())
	assert.Equal(t, caption.FavoritesOnly+style.MenuArrow, albumsMenus(&vw, 80, pal)[2].Text)
}

// TestDrawAlbumsTab covers the Albums tab drawing the album detail while it is open, and the list
// with its pickers otherwise.
func TestDrawAlbumsTab(t *testing.T) {
	t.Parallel()

	pal := designtest.Palette(t)
	vw := designView(t, "albums-120x36-playing.txt")
	st := designtest.HistoryState()
	area := mainPanelRect(layout.FullMinWidth, 36)

	cv := canvas.New(layout.FullMinWidth, 36, pal.Base)
	drawAlbumsTab(cv, &area, &st, &vw, pal)
	assert.Contains(t, cv.Plain(), "source Local ▾ · sort Recently added ▾")

	vw.detail = detailBoardState(t)

	cv = canvas.New(layout.FullMinWidth, 36, pal.Base)
	drawAlbumsTab(cv, &area, &st, &vw, pal)
	assert.Contains(t, cv.Plain(), detail.BackHint)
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
		_, ok = act(sortPickerZone{})
		assert.False(t, ok)
	}

	_, ok = m.viewScroll(sortPickerZone{}, keymap.Down)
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
	require.NotNil(t, m.view.detail)
	assert.Equal(t, "Dummy", m.view.detail.Album().Title)

	pressAndLoad(t, m, keyRune('v'))
	assert.True(t, m.view.albums.GridOn(), "the album detail keeps v from the grid")

	pressAndLoad(t, m, keyRune('2'))
	assert.Nil(t, m.view.detail)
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
		require.NotNil(t, r.m.view.detail)
		assert.Equal(t, "Dummy", r.m.view.detail.Album().Title)
	}
}

// TestDrawAlbumGridSourceMenu covers the source menu hanging over the grid while it is open, as
// it does over the list.
func TestDrawAlbumGridSourceMenu(t *testing.T) {
	t.Parallel()

	vw := designView(t, "albums-120x36-source-menu.txt")
	cmd, ok := vw.albums.GridKey(keymap.ViewToggle)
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
