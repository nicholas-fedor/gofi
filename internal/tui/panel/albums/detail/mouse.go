// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package detail

import (
	tea "charm.land/bubbletea/v2"

	"github.com/nicholas-fedor/gofi/internal/catalog"
	"github.com/nicholas-fedor/gofi/internal/format"
	"github.com/nicholas-fedor/gofi/internal/playback/queue"
	"github.com/nicholas-fedor/gofi/internal/tui/components/detail"
	"github.com/nicholas-fedor/gofi/internal/tui/components/scrollbar"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/ask"
	"github.com/nicholas-fedor/gofi/internal/tui/panel/view"
)

// artistZone is the album's artist, which opens the artist's albums on its source.
type artistZone struct {
	// artist is the artist.
	artist catalog.Artist
}

// Click acts on a click of one of the album detail's zones:
//   - a row puts the cursor on its track and drops the tracks the user picked.
//   - Play and Shuffle play the album from its first track, Shuffle with shuffle turned on first.
//   - Add to queue adds the album, as A does.
//   - the back hint closes the detail, as esc does.
//   - the artist asks to open the artist's albums.
//
// Parameters:
//   - tag: the tag of the zone the click hit.
//
// Returns:
//   - tea.Cmd: the command the click starts, or nil.
//   - bool: whether the zone is the album detail's.
func (d *Detail) Click(tag any) (tea.Cmd, bool) {
	list := &d.list

	switch zone := tag.(type) {
	case detail.RowZone:
		list.Selection.Clear()
		list.Point(zone.Index)

		return nil, true
	case detail.PlayZone:
		if len(list.Tracks) == 0 {
			return nil, true
		}

		return detail.Play(zone, d.rt.Call, d.rt.Player, queue.Of(list.Tracks)), true
	case detail.AddZone:
		return d.addAlbum(), true
	case detail.BackZone:
		d.Close()

		return nil, true
	case artistZone:
		return ask.Ask(view.OpenArtistMsg{Artist: zone.artist}), true
	default:
		return nil, false
	}
}

// Context acts on a right click of a track's row. On a track the user picked it gives the menu of
// every track picked, titled with their count: Play, Play next and Add to queue. On any other
// track it drops the tracks picked, puts the cursor on the track, as a click does, and gives the
// entries of its context menu that are the detail's own: Play, Play next, Add to queue and Add
// album.
//
// Parameters:
//   - tag: the tag of the zone the right click hit.
//
// Returns:
//   - view.ContextMenu: the track's title and the detail's own entries of its menu.
//   - tea.Cmd: nil, as selecting a track loads nothing.
//   - bool: whether the zone is a track's row.
func (d *Detail) Context(tag any) (view.ContextMenu, tea.Cmd, bool) {
	zone, ok := tag.(detail.RowZone)
	if !ok {
		return view.ContextMenu{}, nil, false
	}

	if d.list.Selection.Has(zone.Index) {
		d.list.Point(zone.Index)

		return view.ContextMenu{Title: format.Tracks(d.list.Selection.Len()), Entries: view.PlayEntries(), Places: nil},
			nil, true
	}

	d.list.Selection.Clear()
	d.list.Point(zone.Index)

	row, _ := d.Focused()

	return view.ContextMenu{Title: row.Title(), Entries: view.TrackEntries(), Places: nil}, nil, true
}

// CursorZone returns the tag of the row of the track under the cursor, whose menu the menu key
// opens.
//
// Returns:
//   - any: the tag, or nil while the cursor is on no row.
func (d *Detail) CursorZone() any {
	if d.list.Pos.Cursor >= len(d.list.Tracks) {
		return nil
	}

	return detail.RowZone{Index: d.list.Pos.Cursor}
}

// DoubleClick acts on a double-click of a track row: it selects the track and plays the
// album from it, as enter does.
//
// Parameters:
//   - tag: the tag of the zone the double-click hit.
//
// Returns:
//   - tea.Cmd: the play command, or nil.
//   - bool: whether the zone is one the album detail plays from.
func (d *Detail) DoubleClick(tag any) (tea.Cmd, bool) {
	return d.list.DoubleClick(tag, d.play)
}

// Pick acts on a click with ctrl or shift held on a track's row: ctrl picks the track, or drops it
// while it is picked, and shift picks the tracks from the anchor to it. The cursor moves to the
// track.
//
// Parameters:
//   - tag: the tag of the zone the click hit.
//   - pick: how the click picks.
//
// Returns:
//   - tea.Cmd: nil, as picking a track loads nothing.
//   - bool: whether the zone is a track's row.
func (d *Detail) Pick(tag any, pick view.Pick) (tea.Cmd, bool) {
	zone, ok := tag.(detail.RowZone)
	if !ok {
		return nil, false
	}

	switch pick {
	case view.PickRange:
		d.list.ExtendTo(zone.Index)
	case view.PickOne:
		d.list.SelectAt(zone.Index)
	default:
		return nil, false
	}

	return nil, true
}

// Scroll acts on a step of the wheel over a track row: it scrolls the tracks 3 rows and leaves
// the cursor on its track.
//
// Parameters:
//   - tag: the tag of the zone under the pointer.
//   - key: keymap.Up for a step up, or keymap.Down for a step down.
//
// Returns:
//   - tea.Cmd: nil, since scrolling starts nothing.
//   - bool: whether the zone is one the album detail scrolls.
func (d *Detail) Scroll(tag any, key string) (tea.Cmd, bool) {
	if _, ok := tag.(detail.RowZone); !ok {
		return nil, false
	}

	d.list.Wheel(key)

	return nil, true
}

// ScrollTo shows the window of tracks a press or a drag on the detail's scrollbar asks for.
//
// Parameters:
//   - to: the window.
//
// Returns:
//   - bool: whether the window is of the detail's scrollbar.
func (d *Detail) ScrollTo(to scrollbar.To) bool {
	return d.list.ScrollTo(to)
}
