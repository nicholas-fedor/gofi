// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package tui

import (
	"time"

	tea "charm.land/bubbletea/v2"

	"github.com/nicholas-fedor/gofi/internal/library/favorites"
	"github.com/nicholas-fedor/gofi/internal/media"
	"github.com/nicholas-fedor/gofi/internal/playback"
	"github.com/nicholas-fedor/gofi/internal/source"
	"github.com/nicholas-fedor/gofi/internal/ui/theme"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/artwork"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/canvas"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/keymap"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/layout"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/marks"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/style"
	albumsview "github.com/nicholas-fedor/gofi/internal/ui/tui/view/albums"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/widget/grid"
)

// The lineup and the marks serve the Albums view.
var (
	_ albumsview.Favorites = (*marks.Marks)(nil)
)

// newAlbumsView returns the Albums view of a model:
//   - it lists the model's active source.
//   - Favorites only lists the model's favorites while gofi keeps them.
//   - the added times count from the view's clock.
//   - a and A drive the model's controller.
//
// Parameters:
//   - model: the model.
//
// Returns:
//   - *albumsview.State: the view, before it lists a source.
func newAlbumsView(model *Model) *albumsview.State {
	var favs func(browser source.Browser, key string) source.Browser

	if lib := model.opts.Favorites; lib != nil {
		favs = func(browser source.Browser, key string) source.Browser {
			return albumsview.FavoriteBrowser(lib, browser, key)
		}
	}

	return albumsview.New(albumsview.Deps{
		Lineup:    viewLineup{lineup: model.lineup, kind: kindAlbums},
		Ctrl:      model.ctrl,
		Active:    model.albumsSource,
		Favorites: favs,
		Now:       func() time.Time { return model.view.now() },
		Load:      model.loadItems,
		Log:       &model.log,
	})
}

// albumsSource returns the active source as the Albums view lists it.
//
// Returns:
//   - *albumsview.Source: the source, or nil when there is none.
func (m *Model) albumsSource() *albumsview.Source {
	src, ok := m.lineup.active()
	if !ok {
		return nil
	}

	return &albumsview.Source{Browser: src.Browser, Key: src.Key, Name: src.Name, Sorts: src.Sorts}
}

// albumsKey handles the keys of the Albums tab, in the list and the grid, that the global keys
// leave. The sort menu key opens the sort menu over the panel's sort picker, and esc leaves an
// artist's albums. The view takes the rest, such as enter, which opens the album detail of the
// album under the cursor.
//
// Parameters:
//   - key: the key press.
//
// Returns:
//   - tea.Cmd: the command the key starts, or nil.
func (m *Model) albumsKey(key string) tea.Cmd {
	switch key {
	case keymap.SortMenu:
		m.openSort()

		return nil
	case keymap.Esc:
		if m.view.albums.Artist().Ref == "" {
			return nil
		}

		return m.leaveArtist()
	default:
		cmd, _ := m.view.albums.Key(key)

		return cmd
	}
}

// albumsViewKey hands a key press of the Albums tab to the view before the global keys: the view
// toggle key, and while the grid shows, the keys that move between its cards. The album detail,
// while it shows, takes the keys instead.
//
// Parameters:
//   - key: the key press.
//
// Returns:
//   - tea.Cmd: the command that loads the albums the grid shows, or nil.
//   - bool: whether the view took the key.
func (m *Model) albumsViewKey(key string) (tea.Cmd, bool) {
	if m.view.detail != nil {
		return nil, false
	}

	return m.view.albums.GridKey(key)
}

// albumsMsg handles the messages of the Albums view: its pages, and its request to open the album
// detail of an album of the active source.
//
// Parameters:
//   - msg: the message.
//
// Returns:
//   - tea.Cmd: the command the message starts, or nil.
//   - bool: whether the message was the Albums view's.
func (m *Model) albumsMsg(msg tea.Msg) (tea.Cmd, bool) {
	if cmd, ok := m.view.albums.Update(msg); ok {
		return cmd, true
	}

	open, ok := msg.(albumsview.OpenMsg)
	if !ok {
		return nil, false
	}

	src, ok := m.lineup.active()
	if !ok {
		return nil, true
	}

	return m.openAlbumDetail(&open.Album, &src), true
}

// drawAlbumsTab draws the panel of the Albums tab. While the album detail is open, it draws the
// detail. Otherwise it draws the Albums view's list or grid, with the source and sort pickers in
// its top border. The source or the sort menu shows over it while one is open.
//
// Parameters:
//   - cv: the canvas to draw on.
//   - area: where the panel goes, including its border.
//   - st: the playback state, which marks the playing album or track.
//   - vw: the TUI state, which holds the view, its detail, the menus, the covers and the marks.
//   - pal: the styles to draw with.
func drawAlbumsTab(cv *canvas.Canvas, area *layout.Rect, st *playback.State, vw *view, pal *style.Palette) {
	if vw.detail != nil {
		drawAlbumDetailTab(cv, area, st, vw, pal)

		return
	}

	bg := pal.Theme.Color(theme.Background)
	look := albumsview.Look{
		Favorites: &vw.marks,
		Cover: func(album *media.Album) *artwork.Tile {
			return vw.artwork.Cover(album.Source, album.Ref, grid.CardTile(), bg)
		},
		Menus: albumsMenus(vw, area.Width, pal),
	}
	spec := albumsview.Draw(cv, area, st, vw.albums, &look, pal)

	markPickers(cv, area, &spec)
	drawListMenus(cv, area, &spec, albumNames(vw.albums), vw, pal)
}

// albumsMenus returns the pickers in the Albums panel's top border: the source, then the order in
// use for the listing or Favorites only. The order's picker takes the accent color while the sort
// menu is open. A wide panel shows their names.
//
// Parameters:
//   - vw: the TUI state, which holds the view and the menus, which color their pickers while they
//     are open.
//   - width: the width of the panel, including its border.
//   - pal: the styles to draw with.
//
// Returns:
//   - []style.Segment: the pickers.
func albumsMenus(vw *view, width int, pal *style.Palette) []style.Segment {
	paint := pal.Style(theme.TextMuted, theme.Background, false)
	if vw.sort.open {
		paint = pal.Style(theme.Accent, theme.Background, false)
	}

	name := sortName(vw.albums.Order())
	if vw.albums.FavoritesOnly() {
		name = favoritesOnlyCopy
	}

	order := style.Segment{Style: paint, Text: name + style.MenuArrow}

	return listMenus(sourcePicker(vw.albums.Source(), &vw.menu, pal), order, width, pal)
}

// albumsActionRow returns the row under the cursor of the Albums tab, which the favorite and add
// to playlist keys act on: the track under the album detail's cursor while it shows, or else the
// album under the list's or the grid's.
//
// Parameters:
//   - vw: the TUI state, which holds the Albums view and its detail.
//
// Returns:
//   - actionRow: the row.
//   - bool: whether the cursor is on a loaded row.
func albumsActionRow(vw *view) (actionRow, bool) {
	if vw.detail != nil {
		row := rowOf(favorites.KindTrack)
		track, ok := vw.detail.Focused()

		row.track = track

		return row, ok
	}

	row := rowOf(favorites.KindAlbum)
	album, ok := vw.albums.Focused()

	row.album = album

	return row, ok
}
