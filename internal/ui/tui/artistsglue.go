// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package tui

import (
	"context"
	"slices"

	tea "charm.land/bubbletea/v2"

	"github.com/nicholas-fedor/gofi/internal/library/favorites"
	"github.com/nicholas-fedor/gofi/internal/playback"
	"github.com/nicholas-fedor/gofi/internal/sources"
	"github.com/nicholas-fedor/gofi/internal/ui/theme"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/canvas"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/layout"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/style"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/view/artists"
)

// artistsSourceSet is the source set as the Artists view lists under it.
type artistsSourceSet struct {
	// set is the source set.
	set *sourceSet
}

// viewFavorites is the favorites marks as the views that mark favorites read them.
type viewFavorites struct {
	// marks is which rows are favorites.
	marks *favoriteMarks
}

// The source set and the marks serve the Artists view, and the marks serve the album detail.
var (
	_ artists.Lineup    = artistsSourceSet{set: nil}
	_ artists.Favorites = viewFavorites{marks: nil}
)

// Generation returns the context and number of the source set's current generation.
//
// Returns:
//   - [context.Context]: the generation's context.
//   - uint64: the generation.
func (l artistsSourceSet) Generation() (context.Context, uint64) {
	return l.set.generation()
}

// Report sets the status of a source from the outcome of a call made in a generation.
//
// Parameters:
//   - gen: the generation the call was made in.
//   - key: the source's key.
//   - err: the call's failure, or nil.
func (l artistsSourceSet) Report(gen uint64, key string, err error) {
	l.set.report(gen, key, err)
}

// Tallied records how many artists a source lists.
//
// Parameters:
//   - key: the source's key.
//   - total: the artists it lists.
func (l artistsSourceSet) Tallied(key string, total int) {
	l.set.tallied(key, kindArtists, total)
}

// Album reports whether an album is a favorite, as the marks last answered.
//
// Parameters:
//   - album: the album.
//
// Returns:
//   - bool: whether it is.
func (f viewFavorites) Album(album *sources.Album) bool {
	return f.marks.is(albumMark(album))
}

// Artist reports whether an artist is a favorite, as the marks last answered.
//
// Parameters:
//   - artist: the artist.
//
// Returns:
//   - bool: whether it is.
func (f viewFavorites) Artist(artist *sources.Artist) bool {
	return f.marks.is(artistMark(artist))
}

// Track reports whether a track is a favorite, as the marks last answered.
//
// Parameters:
//   - track: the track.
//
// Returns:
//   - bool: whether it is.
func (f viewFavorites) Track(track *sources.Track) bool {
	return f.marks.track(track)
}

// newArtistsView returns the Artists view of a model: it lists the model's sources, orders one
// artist's albums as the Albums tab's sort menu does, and drives the model's controller.
//
// Parameters:
//   - model: the model.
//
// Returns:
//   - *artists.State: the view, before it first opens.
func newArtistsView(model *Model) *artists.State {
	return artists.New(artists.Deps{
		Lineup: artistsSourceSet{set: model.lineup},
		Ctrl:   model.ctrl,
		Order:  func() sources.AlbumSort { return model.view.albums.ArtistOrder() },
		Call:   model.call,
		Load:   model.loadItems,
		Log:    &model.log,
	})
}

// openArtists opens the Artists view on the active source.
//
// Returns:
//   - tea.Cmd: the commands for the pages of artists missing around the cursor, or nil.
func (m *Model) openArtists() tea.Cmd {
	src, ok := m.lineup.active()
	if !ok {
		return m.view.artists.Open(nil)
	}

	return m.view.artists.Open(&artists.Source{Browser: src.Browser, Key: src.Key, Name: src.Name})
}

// drawArtistsTab draws the Artists view's panel with the source picker in its top border, and
// the source menu over it while it is open.
//
// Parameters:
//   - cv: the canvas to draw on.
//   - area: where the panel goes.
//   - st: the playback state, which marks the playing track.
//   - vw: the TUI state, which holds the view, the source menu and the marks.
//   - pal: the styles to draw with.
func drawArtistsTab(cv *canvas.Canvas, area *layout.Rect, st *playback.State, vw *view, pal *style.Palette) {
	look := artists.Look{
		Favorites: viewFavorites{marks: &vw.marks}, Menus: artistsMenus(vw.artists, &vw.menu, area.Width, pal),
	}
	spec := artists.Draw(cv, area, st, vw.artists, &look, pal)

	markSourcePicker(cv, area, &spec)

	if vw.menu.open {
		drawSourceMenu(cv, area, sourcePickerCol(area, &spec), &vw.menu, pal)
	}
}

// artistsMenus returns the source picker of the Artists panel's top border, which a wide panel
// names, or none before the view lists a source.
//
// Parameters:
//   - state: the Artists view.
//   - menu: the source menu, which colors the picker while it is open.
//   - width: the width of the panel, including its border.
//   - pal: the styles to draw with.
//
// Returns:
//   - []style.Segment: the picker, after its label in a wide panel, or nil.
func artistsMenus(state *artists.State, menu *sourceMenu, width int, pal *style.Palette) []style.Segment {
	name := state.Source()
	if name == "" {
		return nil
	}

	menus := []style.Segment{sourcePicker(name, menu, pal)}

	if layout.Wide(width) {
		label := style.Segment{Style: pal.Style(theme.TextDim, theme.Background, false), Text: sourcePrefix}

		menus = slices.Insert(menus, 0, label)
	}

	return menus
}

// artistsFavoriteKeys appends the keys of the Artists view's rows: its artists, the picked
// artist's albums and the picked album's tracks.
//
// Parameters:
//   - keys: the keys so far.
//   - state: the Artists view.
//
// Returns:
//   - []favorites.Key: keys with the view's.
func artistsFavoriteKeys(keys []favorites.Key, state *artists.State) []favorites.Key {
	for artist := range state.Artists() {
		keys = append(keys, artistMark(&artist))
	}

	for album := range state.Albums() {
		keys = append(keys, albumMark(&album))
	}

	for track := range state.Tracks() {
		keys = append(keys, trackMark(track.Source, track.Ref))
	}

	return keys
}

// artistsRow returns the row under the cursor of the Artists view's column in focus as the row
// the keys act on: an artist, an album or a track.
//
// Parameters:
//   - state: the Artists view.
//
// Returns:
//   - actionRow: the row.
//   - bool: whether the cursor is on a loaded row.
func artistsRow(state *artists.State) (actionRow, bool) {
	focused, ok := state.Focused()
	if !ok {
		return actionRow{}, false
	}

	switch focused.Pane {
	case artists.PaneArtists:
		row := rowOf(favorites.KindArtist)

		row.artist = focused.Artist

		return row, true
	case artists.PaneAlbums:
		row := rowOf(favorites.KindAlbum)

		row.album = focused.Album

		return row, true
	default:
		row := rowOf(favorites.KindTrack)

		row.track = focused.Track

		return row, true
	}
}

// artistsClick hands a click to the Artists view when it hit one of the view's rows.
//
// Parameters:
//   - tag: the tag of the zone the click hit.
//
// Returns:
//   - tea.Cmd: the command the click starts, or nil.
//   - bool: whether the zone is the Artists view's.
func (m *Model) artistsClick(tag any) (tea.Cmd, bool) {
	return m.view.artists.Click(tag)
}

// artistsDoubleClick hands a double-click to the Artists view when it hit one of the view's
// rows.
//
// Parameters:
//   - tag: the tag of the zone the double-click hit.
//
// Returns:
//   - tea.Cmd: the command the double-click starts, or nil.
//   - bool: whether the zone is one the Artists view opens.
func (m *Model) artistsDoubleClick(tag any) (tea.Cmd, bool) {
	return m.view.artists.DoubleClick(tag)
}

// artistsScroll hands a step of the wheel to the Artists view when it turned over one of the
// view's rows.
//
// Parameters:
//   - tag: the tag of the zone under the pointer.
//   - key: keymap.Up for a step up, or keymap.Down for a step down.
//
// Returns:
//   - tea.Cmd: the command the step starts, or nil.
//   - bool: whether the zone is one the Artists view scrolls.
func (m *Model) artistsScroll(tag any, key string) (tea.Cmd, bool) {
	return m.view.artists.Scroll(tag, key)
}
