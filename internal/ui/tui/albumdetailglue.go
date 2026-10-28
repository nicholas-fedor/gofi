// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package tui

import (
	"context"

	tea "charm.land/bubbletea/v2"

	"github.com/nicholas-fedor/gofi/internal/library/favorites"
	"github.com/nicholas-fedor/gofi/internal/media"
	"github.com/nicholas-fedor/gofi/internal/playback"
	"github.com/nicholas-fedor/gofi/internal/source"
	"github.com/nicholas-fedor/gofi/internal/ui/theme"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/canvas"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/layout"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/marks"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/style"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/view/albumdetail"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/widget/detail"
)

// albumDetailSourceSet is the source set as the album detail loads under it.
type albumDetailSourceSet struct {
	// set is the source set.
	set *sourceSet
}

// The source set and the marks serve the album detail.
var (
	_ albumdetail.Lineup    = albumDetailSourceSet{set: nil}
	_ albumdetail.Favorites = (*marks.Marks)(nil)
)

// Generation returns the context and number of the source set's current generation.
//
// Returns:
//   - [context.Context]: the generation's context.
//   - uint64: the generation.
func (l albumDetailSourceSet) Generation() (context.Context, uint64) {
	return l.set.generation()
}

// Report sets the status of a source from the outcome of a call made in a generation.
//
// Parameters:
//   - gen: the generation the call was made in.
//   - key: the source's key.
//   - err: the call's failure, or nil.
func (l albumDetailSourceSet) Report(gen uint64, key string, err error) {
	l.set.report(gen, key, err)
}

// openAlbumDetail opens the album detail of an album in place of the Albums tab's list and asks
// its source for the album's tracks, under the source's current generation, so a source switch
// cancels the request.
//
// Parameters:
//   - album: the album.
//   - src: the album's source.
//
// Returns:
//   - tea.Cmd: the command that loads the tracks.
func (m *Model) openAlbumDetail(album *media.Album, src *source.Connection) tea.Cmd {
	m.view.detail = albumdetail.New(album, albumdetail.Deps{
		Lineup: albumDetailSourceSet{set: m.lineup}, Ctrl: m.ctrl, Call: m.call, Log: &m.log,
	})
	m.view.detail.Resize(panelHeight(m.height))

	return m.view.detail.Load(src.Browser)
}

// reloadDetail asks the active source again for the tracks of the open album detail, as a
// refresh of the source does, or does nothing while no detail shows.
//
// Returns:
//   - tea.Cmd: the command that loads the tracks, or nil.
func (m *Model) reloadDetail() tea.Cmd {
	src, ok := m.lineup.active()
	if m.view.detail == nil || !ok {
		return nil
	}

	return m.view.detail.Load(src.Browser)
}

// closeDetail closes the detail of the open view, the album detail on the Albums tab or the
// playlist detail on the Playlists view, so its list shows again.
func (vw *view) closeDetail() {
	if vw.tab == tabPlaylists {
		vw.lists.Close()

		return
	}

	vw.detail = nil
}

// detailAlbum returns the album the open view's detail shows in place of its list: the album of
// the album detail on the Albums tab, or the playlist's row of the playlist detail on the
// Playlists view.
//
// Returns:
//   - media.Album: the album.
//   - bool: whether a detail shows.
func (vw *view) detailAlbum() (media.Album, bool) {
	switch {
	case vw.tab == tabAlbums && vw.detail != nil:
		return vw.detail.Album(), true
	case vw.tab == tabPlaylists && vw.lists.Detailed():
		return vw.lists.Opened()
	default:
		return media.Album{}, false
	}
}

// drawAlbumDetailTab draws the album detail's panel with the album's cover.
//
// Parameters:
//   - cv: the canvas to draw on.
//   - area: where the panel goes, including its border.
//   - st: the playback state, which marks the playing track.
//   - vw: the TUI state, which holds the detail, the covers and the marks.
//   - pal: the styles to draw with.
func drawAlbumDetailTab(cv *canvas.Canvas, area *layout.Rect, st *playback.State, vw *view, pal *style.Palette) {
	album := vw.detail.Album()
	look := albumdetail.Look{
		Favorites: &vw.marks,
		Cover:     vw.artwork.Cover(album.Source, album.Ref, detail.Tile(), pal.Theme.Color(theme.Background)),
	}

	albumdetail.Draw(cv, area, st, vw.detail, &look, pal)
}

// albumDetailClick hands a click to the album detail when it hit one of its zones on the Albums
// tab.
//
// Parameters:
//   - tag: the tag of the zone the click hit.
//
// Returns:
//   - tea.Cmd: the command the click starts, or nil.
//   - bool: whether the zone is the album detail's.
func (m *Model) albumDetailClick(tag any) (tea.Cmd, bool) {
	if m.view.tab != tabAlbums || m.view.detail == nil {
		return nil, false
	}

	return m.view.detail.Click(tag)
}

// albumDetailDoubleClick hands a double-click to the album detail when it hit one of its tracks
// on the Albums tab.
//
// Parameters:
//   - tag: the tag of the zone the double-click hit.
//
// Returns:
//   - tea.Cmd: the command the double-click starts, or nil.
//   - bool: whether the zone is one the album detail plays from.
func (m *Model) albumDetailDoubleClick(tag any) (tea.Cmd, bool) {
	if m.view.tab != tabAlbums || m.view.detail == nil {
		return nil, false
	}

	return m.view.detail.DoubleClick(tag)
}

// albumDetailScroll hands a step of the wheel to the album detail when it turned over one of its
// tracks on the Albums tab.
//
// Parameters:
//   - tag: the tag of the zone under the pointer.
//   - key: keymap.Up for a step up, or keymap.Down for a step down.
//
// Returns:
//   - tea.Cmd: the command the step starts, or nil.
//   - bool: whether the zone is one the album detail scrolls.
func (m *Model) albumDetailScroll(tag any, key string) (tea.Cmd, bool) {
	if m.view.tab != tabAlbums || m.view.detail == nil {
		return nil, false
	}

	return m.view.detail.Scroll(tag, key)
}

// albumDetailKeys appends the keys of the album detail: the album's own and its tracks'.
//
// Parameters:
//   - keys: the keys so far.
//   - open: the detail, or nil.
//
// Returns:
//   - []favorites.Key: keys with the detail's.
func albumDetailKeys(keys []favorites.Key, open *albumdetail.State) []favorites.Key {
	if open == nil {
		return keys
	}

	album := open.Album()

	keys = append(keys, favorites.AlbumKey(&album))

	for track := range open.Tracks() {
		keys = append(keys, favorites.TrackKey(track.Source, track.Ref))
	}

	return keys
}
