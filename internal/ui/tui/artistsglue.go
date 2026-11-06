// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package tui

import (
	"slices"
	"strconv"

	tea "charm.land/bubbletea/v2"

	"github.com/nicholas-fedor/gofi/internal/library/favorites"
	"github.com/nicholas-fedor/gofi/internal/media"
	"github.com/nicholas-fedor/gofi/internal/playback"
	"github.com/nicholas-fedor/gofi/internal/ui/theme"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/canvas"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/layout"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/marks"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/style"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/toast"
	tuiview "github.com/nicholas-fedor/gofi/internal/ui/tui/view"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/view/artists"
)

// Copy of the toasts of an artist's add that stopped partway, from the artist add toast legend.
const (
	// toastStoppedAddingTitle starts the title of the toast of an add the user stopped, before the
	// artist's name.
	toastStoppedAddingTitle = "Stopped adding "
	// toastCouldNotAddTitle starts the title of the toast of an add that failed, before the
	// artist's name.
	toastCouldNotAddTitle = "Could not add "
	// albumsOfCopy parts the albums added from how many the artist has.
	albumsOfCopy = " of "
	// albumsAddedCopy follows how many albums the artist has.
	albumsAddedCopy = " albums added"
)

// The lineup and the marks serve the Artists view, and the marks serve the album detail.
var (
	_ artists.Favorites = (*marks.Marks)(nil)
)

// newArtistsView returns the Artists view of a model. It lists the model's sources and orders one
// artist's albums as the Albums tab's sort menu does. It drives the model's controller.
//
// Parameters:
//   - model: the model.
//
// Returns:
//   - *artists.State: the view, before it first opens.
func newArtistsView(model *Model) *artists.State {
	return artists.New(artists.Deps{
		Lineup: viewLineup{lineup: model.lineup, kind: kindArtists},
		Ctrl:   model.ctrl,
		Order:  func() media.AlbumSort { return model.view.albums.ArtistOrder() },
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

	return m.view.artists.Open(&artists.Source{
		Browser: src.Browser, Artists: src.Artists, Key: src.Key, Name: src.Name,
	})
}

// artistsMsg takes the end of an artist's add that stopped partway, as a toast that says where
// it stopped: an info toast for an add the user stopped, and an error toast for one that failed.
// The view logged the failure.
//
// Parameters:
//   - msg: the message.
//
// Returns:
//   - tea.Cmd: the toast's command, or nil.
//   - bool: whether the message was the end of an artist's add.
func (m *Model) artistsMsg(msg tea.Msg) (tea.Cmd, bool) {
	ended, ok := msg.(artists.AddEndedMsg)
	if !ok {
		return nil, false
	}

	// A stop or failure partway leaves at least one album added of two or more.
	added := strconv.Itoa(ended.Added) + albumsOfCopy + strconv.Itoa(ended.Albums) + albumsAddedCopy

	switch {
	case ended.Err == nil:
		return m.view.toasts.Push(toast.Info, toastStoppedAddingTitle+ended.Artist, added), true
	case ended.Added == 0:
		return m.view.toasts.Push(toast.Error, toastCouldNotAddTitle+ended.Artist, toast.LogBody), true
	default:
		return m.view.toasts.Push(toast.Error, toastCouldNotAddTitle+ended.Artist,
			added+style.Separator+toast.LogBody), true
	}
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
		Favorites: &vw.marks, Menus: artistsMenus(vw.artists, &vw.menu, area.Width, pal),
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
		keys = append(keys, favorites.ArtistKey(&artist))
	}

	for album := range state.Albums() {
		keys = append(keys, favorites.AlbumKey(&album))
	}

	for track := range state.Tracks() {
		keys = append(keys, favorites.TrackKey(track.Source, track.Ref))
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
//   - tuiview.Row: the row.
//   - bool: whether the cursor is on a loaded row.
func artistsRow(state *artists.State) (tuiview.Row, bool) {
	focused, ok := state.Focused()
	if !ok {
		return tuiview.Row{}, false
	}

	switch focused.Pane {
	case artists.PaneArtists:
		row := tuiview.RowOf(favorites.KindArtist)

		row.Artist = focused.Artist

		return row, true
	case artists.PaneAlbums:
		row := tuiview.RowOf(favorites.KindAlbum)

		row.Album = focused.Album

		return row, true
	default:
		row := tuiview.RowOf(favorites.KindTrack)

		row.Track = focused.Track

		return row, true
	}
}
