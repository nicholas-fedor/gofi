// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package detail

import (
	tea "charm.land/bubbletea/v2"

	"github.com/nicholas-fedor/gofi/internal/library/favorites"
	"github.com/nicholas-fedor/gofi/internal/tui/components/caption"
	"github.com/nicholas-fedor/gofi/internal/tui/components/detail"
	"github.com/nicholas-fedor/gofi/internal/tui/components/menu"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/keymap"
	"github.com/nicholas-fedor/gofi/internal/tui/panel/view"
)

// Click acts on a click of one of the detail's zones.
//
// A row selects its track. Play and Shuffle play the playlist from its first track that can play,
// and Shuffle turns shuffle on first. Add to queue adds the playlist, as A does. The back hint is
// the caller's, which closes the detail as esc does.
//
// Parameters:
//   - tag: the tag of the zone the click hit.
//
// Returns:
//   - tea.Cmd: the command the click starts, or nil.
//   - bool: whether the zone is the detail's.
func (d *Detail) Click(tag any) (tea.Cmd, bool) {
	switch zone := tag.(type) {
	case detail.RowZone:
		d.list.Point(zone.Index)

		return nil, true
	case detail.PlayZone:
		if len(d.list.Tracks) == 0 {
			return nil, true
		}

		return detail.Play(zone, d.call, d.ctrl, d.queue()), true
	case detail.AddZone:
		return d.addAlbum(), true
	default:
		return nil, false
	}
}

// Context acts on a right click of a row: it selects the row, as a click does, and gives its title
// and the detail's own entries of its context menu.
//
// A track takes Play, Add to queue and Add playlist. On one of the user's playlists it also takes
// Move up and Move down, each left out where the entry cannot move that way, then Remove. An album
// or an artist of Favorites takes Open, and a station takes Play.
//
// Parameters:
//   - tag: the tag of the zone the right click hit.
//
// Returns:
//   - view.ContextMenu: the row's title and the detail's own entries of its menu.
//   - bool: whether the zone is a loaded row of the detail.
func (d *Detail) Context(tag any) (view.ContextMenu, bool) {
	zone, ok := tag.(detail.RowZone)
	if !ok {
		return view.ContextMenu{}, false
	}

	d.list.Point(zone.Index)

	row, ok := d.Focused()
	if !ok {
		return view.ContextMenu{}, false
	}

	return view.ContextMenu{Title: row.Title(), Entries: d.contextEntries(&row), Places: nil}, true
}

// CursorZone returns the tag of the row under the cursor, whose menu the menu key opens.
//
// Returns:
//   - any: the tag, or nil while the cursor is on no row.
func (d *Detail) CursorZone() any {
	if d.list.Pos.Cursor >= len(d.list.Tracks) {
		return nil
	}

	return detail.RowZone{Index: d.list.Pos.Cursor}
}

// DoubleClick acts on a double-click of a track, which selects the track and plays from it.
//
// Parameters:
//   - tag: the tag of the zone the double-click hit.
//
// Returns:
//   - tea.Cmd: the play command, or nil.
//   - bool: whether the zone is a track of the detail.
func (d *Detail) DoubleClick(tag any) (tea.Cmd, bool) {
	return d.list.DoubleClick(tag, d.play)
}

// Scroll acts on a step of the wheel over a track, which moves the cursor as the arrow keys do.
//
// Parameters:
//   - tag: the tag of the zone under the pointer.
//   - key: keymap.Up for a step up, or keymap.Down for a step down.
//
// Returns:
//   - bool: whether the zone is a track of the detail.
func (d *Detail) Scroll(tag any, key string) bool {
	if _, ok := tag.(detail.RowZone); !ok {
		return false
	}

	d.list.Move(key)

	return true
}

// Backs reports whether a zone is the detail's way back, whose click closes the detail.
//
// Parameters:
//   - tag: the tag of the zone.
//
// Returns:
//   - bool: whether it is the back hint.
func (*Detail) Backs(tag any) bool {
	_, ok := tag.(detail.BackZone)

	return ok
}

// contextEntries returns the detail's own entries of a row's context menu, each naming the key
// that does the same.
//
// Parameters:
//   - row: the row under the cursor.
//
// Returns:
//   - []menu.ContextItem: the entries.
func (d *Detail) contextEntries(row *view.Row) []menu.ContextItem {
	switch row.Kind {
	case favorites.KindAlbum, favorites.KindArtist:
		return []menu.ContextItem{{Ask: nil, Label: caption.OpenLabel, Key: keymap.Enter}}
	case favorites.KindStation:
		return []menu.ContextItem{{Ask: nil, Label: caption.PlayLabel, Key: keymap.Enter}}
	default:
		// A track takes the entries below.
	}

	entries := append(view.PlayEntries(),
		menu.ContextItem{Ask: nil, Label: caption.AddPlaylistLabel, Key: keymap.AddAlbum})
	if !d.edits() {
		return entries
	}

	at := d.list.Pos.Cursor

	if at > 0 {
		entries = append(entries, menu.ContextItem{Ask: nil, Label: caption.MoveUpLabel, Key: keymap.MoveUp})
	}

	if at < len(d.entries)-1 {
		entries = append(entries, menu.ContextItem{Ask: nil, Label: caption.MoveDownLabel, Key: keymap.MoveDown})
	}

	return append(entries, menu.ContextItem{Ask: nil, Label: caption.RemoveLabel, Key: keymap.Remove})
}
