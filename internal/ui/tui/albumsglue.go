// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package tui

import (
	"context"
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

// albumsSourceSet is the source set as the Albums view lists under it.
type albumsSourceSet struct {
	// set is the source set.
	set *sourceSet
}

// The source set and the marks serve the Albums view.
var (
	_ albumsview.Lineup    = albumsSourceSet{set: nil}
	_ albumsview.Favorites = (*marks.Marks)(nil)
)

// Bump starts a new generation of the source set and cancels the requests of the current one.
func (l albumsSourceSet) Bump() {
	l.set.bump()
}

// Generation returns the context and number of the source set's current generation.
//
// Returns:
//   - [context.Context]: the generation's context.
//   - uint64: the generation.
func (l albumsSourceSet) Generation() (context.Context, uint64) {
	return l.set.generation()
}

// Report sets the status of a source from the outcome of a call made in a generation.
//
// Parameters:
//   - gen: the generation the call was made in.
//   - key: the source's key.
//   - err: the call's failure, or nil.
func (l albumsSourceSet) Report(gen uint64, key string, err error) {
	l.set.report(gen, key, err)
}

// Tallied records how many albums a source lists.
//
// Parameters:
//   - key: the source's key.
//   - total: the albums it lists.
func (l albumsSourceSet) Tallied(key string, total int) {
	l.set.tallied(key, kindAlbums, total)
}

// newAlbumsView returns the Albums view of a model: it lists the model's active source, Favorites
// only lists the model's favorites while gofi keeps them, the added times count from the view's
// clock, and a and A drive the model's controller.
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
		Lineup:    albumsSourceSet{set: model.lineup},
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
// leave: the sort menu key opens the sort menu over the panel's sort picker, esc leaves an
// artist's albums, and the view takes the rest, such as enter, which opens the album detail of the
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

// drawAlbumsTab draws the panel of the Albums tab: the album detail while it is open, and
// otherwise the Albums view's list or grid with the source and sort pickers in its top border,
// and the source or the sort menu over it while one is open.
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
// use for the listing, or Favorites only, in the accent color while the sort menu is open, with
// their names in a wide panel.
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

// albumsClick hands a click to the Albums view when it hit one of the view's zones.
//
// Parameters:
//   - tag: the tag of the zone the click hit.
//
// Returns:
//   - tea.Cmd: the command the click starts, or nil.
//   - bool: whether the zone is the Albums view's.
func (m *Model) albumsClick(tag any) (tea.Cmd, bool) {
	return m.view.albums.Click(tag)
}

// albumsDoubleClick hands a double-click to the Albums view when it hit one of the view's rows or
// cards.
//
// Parameters:
//   - tag: the tag of the zone the double-click hit.
//
// Returns:
//   - tea.Cmd: the command the double-click starts, or nil.
//   - bool: whether the zone is one the Albums view opens.
func (m *Model) albumsDoubleClick(tag any) (tea.Cmd, bool) {
	return m.view.albums.DoubleClick(tag)
}

// albumsScroll hands a step of the wheel to the Albums view when it turned over one of the view's
// rows or cards.
//
// Parameters:
//   - tag: the tag of the zone under the pointer.
//   - key: keymap.Up for a step up, or keymap.Down for a step down.
//
// Returns:
//   - tea.Cmd: the command the step starts, or nil.
//   - bool: whether the zone is one the Albums view scrolls.
func (m *Model) albumsScroll(tag any, key string) (tea.Cmd, bool) {
	return m.view.albums.Scroll(tag, key)
}
