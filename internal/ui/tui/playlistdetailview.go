// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package tui

import (
	"slices"
	"strings"

	tea "charm.land/bubbletea/v2"

	"github.com/nicholas-fedor/gofi/internal/library/favorites"
	"github.com/nicholas-fedor/gofi/internal/playback"
	"github.com/nicholas-fedor/gofi/internal/ui/format"
	"github.com/nicholas-fedor/gofi/internal/ui/theme"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/artwork"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/canvas"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/layout"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/style"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/view/albumdetail"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/widget/table"
)

// drawPlaylistDetail draws the playlist detail panel as the album detail draws an album: the
// playlist's thumbnail, its owner and its videos or tracks in the album's places, and the range of
// the tracks that show in the bottom border. The rows of gofi's own lists name their sources, and
// Favorites and Recently played show each row's kind and say when they hold nothing.
//
// Parameters:
//   - cv: the canvas to draw on.
//   - area: where the panel goes, including its border.
//   - detail: the detail's state.
//   - st: the playback state, whose current item marks the track that plays from the playlist.
//   - cover: the playlist's thumbnail, or nil while the placeholder shows.
//   - marks: which tracks are favorites.
//   - pal: the styles to draw with.
func drawPlaylistDetail(
	cv *canvas.Canvas, area *layout.Rect, detail *playlistDetail, st *playback.State, cover *artwork.Tile,
	marks *favoriteMarks, pal *style.Palette,
) {
	numbers := detail.numbers()
	playing, _ := st.CurrentItem()
	empty := ""

	if detail.builtin() != "" {
		empty = builtinEmptyCopy(detail)
	}

	page := albumdetail.Page{
		Cover:   cover,
		List:    &detail.list,
		Columns: func(part *layout.Rect) table.Table { return playlistTrackTable(part, numbers, detail) },
		Row: func(at int) table.Row {
			row := detailRow(detail, at, numbers[at], &playing)

			row.Favorite = detail.marked(at, marks)

			return row
		},
		Title:    detail.album.Title,
		Footer:   playlistFooter(detail, albumdetail.TrackRows(area.Height)),
		Artist:   detail.album.Artist,
		Meta:     playlistMeta(detail),
		Encoding: format.Encoding(albumdetail.SharedFormat(detail.list.Tracks)),
		Hint:     detailHint(detail),
		Loading:  detailLoadingCopy(detail),
		Empty:    empty,
		Favorite: false,
	}

	albumdetail.DrawPage(cv, area, &page, pal)
}

// drawPlaylistDetailTab draws the playlist detail's panel with the playlist's thumbnail.
//
// Parameters:
//   - cv: the canvas to draw on.
//   - area: where the panel goes, including its border.
//   - st: the playback state, which marks the playing track.
//   - vw: the TUI state, which holds the detail, the covers and the marks.
//   - pal: the styles to draw with.
func drawPlaylistDetailTab(cv *canvas.Canvas, area *layout.Rect, st *playback.State, vw *view, pal *style.Palette) {
	album := &vw.lists.detail.album
	cover := vw.artwork.Cover(album.Source, album.Ref, albumdetail.Tile(), pal.Theme.Color(theme.Background))

	drawPlaylistDetail(cv, area, vw.lists.detail, st, cover, &vw.marks, pal)
}

// playlistMeta returns the meta row of a playlist's detail: its track or video count and its
// length in hours and minutes, or what Favorites or Recently played holds.
//
// Parameters:
//   - detail: the detail's state.
//
// Returns:
//   - string: the known parts, joined by [albumdetail.MetaSeparator].
func playlistMeta(detail *playlistDetail) string {
	if detail.builtin() != "" {
		return builtinMeta(detail)
	}

	count, length := albumdetail.Totals(&detail.album, &detail.list)
	parts := []string{format.PlaylistCount(detail.album.Source, count), playlistLength(length)}

	return strings.Join(
		slices.DeleteFunc(parts, func(part string) bool { return part == "" }), albumdetail.MetaSeparator,
	)
}

// playlistDetailClick hands a click on one of the playlist detail's zones to the detail on the
// Playlists view: a row selects its track, Play and Shuffle play the playlist from its first
// track that can play, Shuffle with shuffle turned on first, Add to queue adds the playlist, as A
// does, and the back hint goes back to the list of playlists, as esc does.
//
// Parameters:
//   - tag: the tag of the zone the click hit.
//
// Returns:
//   - tea.Cmd: the command the click starts, or nil.
//   - bool: whether the zone is the playlist detail's.
func (m *Model) playlistDetailClick(tag any) (tea.Cmd, bool) {
	detail := m.view.lists.detail
	if m.view.tab != tabPlaylists || detail == nil {
		return nil, false
	}

	switch zone := tag.(type) {
	case albumdetail.RowZone:
		detail.list.Point(zone.Index)

		return nil, true
	case albumdetail.PlayZone:
		if len(detail.list.Tracks) == 0 {
			return nil, true
		}

		return zone.Play(m.call, m.ctrl, detail.queue()), true
	case albumdetail.AddZone:
		return detail.addAlbum(), true
	case albumdetail.BackZone:
		return albumdetail.Back, true
	default:
		return nil, false
	}
}

// playlistDetailDoubleClick hands a double-click on a track of the playlist detail to the detail
// on the Playlists view: it selects the track and plays from it, as enter does.
//
// Parameters:
//   - tag: the tag of the zone the double-click hit.
//
// Returns:
//   - tea.Cmd: the play command, or nil.
//   - bool: whether the zone is one the playlist detail plays from.
func (m *Model) playlistDetailDoubleClick(tag any) (tea.Cmd, bool) {
	detail := m.view.lists.detail
	zone, ok := tag.(albumdetail.RowZone)

	if m.view.tab != tabPlaylists || detail == nil || !ok {
		return nil, false
	}

	detail.list.Point(zone.Index)

	return detail.play(), true
}

// playlistDetailScroll hands a step of the wheel over a track of the playlist detail to the
// detail on the Playlists view, which moves its cursor as the arrow keys do.
//
// Parameters:
//   - tag: the tag of the zone under the pointer.
//   - key: keymap.Up for a step up, or keymap.Down for a step down.
//
// Returns:
//   - tea.Cmd: nil, since moving the cursor starts nothing.
//   - bool: whether the zone is one the playlist detail scrolls.
func (m *Model) playlistDetailScroll(tag any, key string) (tea.Cmd, bool) {
	detail := m.view.lists.detail
	_, ok := tag.(albumdetail.RowZone)

	if m.view.tab != tabPlaylists || detail == nil || !ok {
		return nil, false
	}

	detail.list.Move(key)

	return nil, true
}

// playlistDetailKeys appends the keys of the playlist detail: its tracks'.
//
// Parameters:
//   - keys: the keys so far.
//   - detail: the detail, or nil.
//
// Returns:
//   - []favorites.Key: keys with the detail's.
func playlistDetailKeys(keys []favorites.Key, detail *playlistDetail) []favorites.Key {
	if detail == nil {
		return keys
	}

	for i := range detail.list.Tracks {
		keys = append(keys, trackMark(detail.list.Tracks[i].Source, detail.list.Tracks[i].Ref))
	}

	return keys
}
