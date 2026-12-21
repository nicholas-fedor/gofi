// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package detail

import (
	"context"
	"fmt"

	tea "charm.land/bubbletea/v2"

	"github.com/nicholas-fedor/gofi/internal/catalog"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/ask"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/keymap"
)

// EditedMsg reports how a change to a playlist went, which the Playlists view reports and follows
// by listing its playlists again.
type EditedMsg struct {
	// Err is why the playlist did not change, or nil.
	Err error
}

// editEntry runs a change to the entry under the cursor of one of gofi's own playlists.
//
// Parameters:
//   - change: the change, given the entry's position in the playlist.
//
// Returns:
//   - tea.Cmd: the change, or nil when the cursor is on no entry.
func (d *Detail) editEntry(change func(ctx context.Context, at int) error) tea.Cmd {
	if d.list.Pos.Cursor >= len(d.entries) {
		return nil
	}

	at := d.entries[d.list.Pos.Cursor].Position

	return d.edit(func(ctx context.Context) error { return change(ctx, at) })
}

// editKey handles the keys that edit the playlist the detail shows.
//
// e asks for the Rename playlist dialog, and X asks before the playlist is deleted. Where the user
// can change the playlist's entries, x removes the entries the user picked, or the entry under the
// cursor, at once. J and K move the entry under the cursor down and up, and drop the entries
// picked.
//
// Parameters:
//   - key: the key press.
//
// Returns:
//   - tea.Cmd: the ask or the change, or nil.
//   - bool: whether the key was one of them.
func (d *Detail) editKey(key string) (tea.Cmd, bool) {
	switch key {
	case keymap.Edit:
		return ask.Ask(ask.RenamePlaylistMsg{Rename: d.rename(), Name: d.playlist.Title}), true
	case keymap.DeletePlaylist, keymap.DeletePlaylistShift:
		return d.askDelete(d.playlist), true
	case keymap.Remove:
		if !d.edits() {
			return nil, true
		}

		return d.remove(), true
	case keymap.MoveDown, keymap.MoveDownShift, keymap.MoveUp, keymap.MoveUpShift:
		if !d.edits() {
			return nil, true
		}

		// The selection is cleared because the move changes the places it records.
		d.list.Selection.Clear()

		return d.moveEntry(key), true
	default:
		return nil, false
	}
}

// rename returns how the Rename playlist dialog renames the playlist on its source.
//
// Returns:
//   - func(context.Context, string) error: the rename, or nil for one of gofi's own playlists,
//     which the dialog renames by its name.
func (d *Detail) rename() func(ctx context.Context, name string) error {
	if d.own() || d.editor == nil {
		return nil
	}

	editor, ref := d.editor, d.playlist.Ref

	return func(ctx context.Context, name string) error {
		return editor.RenamePlaylist(ctx, ref, name)
	}
}

// remove removes the entries the user picked, or else the entry under the cursor, at once.
//
// Returns:
//   - tea.Cmd: the change, or nil when the cursor is on no entry.
func (d *Detail) remove() tea.Cmd {
	places := d.list.PickedPlaces()
	if len(places) > 0 {
		d.list.Selection.Clear()
	}

	if !d.own() {
		if len(places) == 0 {
			places = []int{d.list.Pos.Cursor}
		}

		return d.removeEntries(places)
	}

	lib, name := d.lib, d.playlist.Title

	if positions := d.positionsAt(places); len(positions) > 0 {
		return d.edit(func(ctx context.Context) error {
			_, err := lib.Remove(ctx, name, positions)

			return wrapped("remove entries", err)
		})
	}

	return d.editEntry(func(ctx context.Context, at int) error {
		_, err := lib.Remove(ctx, name, []int{at})

		return wrapped("remove entry", err)
	})
}

// removeEntries removes the tracks at places from the playlist on its source, each named by its
// track and copy.
//
// Parameters:
//   - places: the tracks' places in the detail.
//
// Returns:
//   - tea.Cmd: the change, or nil when no place holds a track.
func (d *Detail) removeEntries(places []int) tea.Cmd {
	entries := make([]catalog.PlaylistEntry, 0, len(places))

	for _, at := range places {
		if at < len(d.list.Tracks) {
			entries = append(entries, catalog.EntryAt(d.list.Tracks, at))
		}
	}

	if len(entries) == 0 {
		return nil
	}

	editor, ref := d.editor, d.playlist.Ref

	return d.edit(func(ctx context.Context) error {
		return wrapped("remove entries", editor.RemoveFromPlaylist(ctx, ref, entries))
	})
}

// moveEntry moves the entry under the cursor one place down or up, with the cursor, unless it is
// already last or first.
//
// Parameters:
//   - key: the key, a move down key, or a move up key.
//
// Returns:
//   - tea.Cmd: the change, or nil when the entry cannot move that way.
func (d *Detail) moveEntry(key string) tea.Cmd {
	step := 1
	if key == keymap.MoveUp || key == keymap.MoveUpShift {
		step = -1
	}

	from := d.list.Pos.Cursor
	to := from + step

	var cmd tea.Cmd

	if d.own() {
		if to < 0 || to >= len(d.entries) {
			return nil
		}

		lib, name := d.lib, d.playlist.Title

		cmd = d.editEntry(func(ctx context.Context, at int) error {
			_, err := lib.Move(ctx, name, at, at+step)

			return wrapped("move entry", err)
		})
	} else {
		if to < 0 || to >= len(d.list.Tracks) {
			return nil
		}

		cmd = d.moveTrack(from, to)
	}

	if cmd != nil && from == d.list.Pos.Cursor {
		d.list.Pos.Cursor = to
	}

	return cmd
}

// moveTrack moves the track at one place of the playlist to another on its source, naming the
// track it is to follow, or none to move it first.
//
// Parameters:
//   - from: the track's place.
//   - to: its place after the move, one before or after from.
//
// Returns:
//   - tea.Cmd: the change.
func (d *Detail) moveTrack(from, to int) tea.Cmd {
	entry := catalog.EntryAt(d.list.Tracks, from)

	// Down, it follows the track now at to. Up, it follows the track before that one.
	follow := to
	if to < from {
		follow = to - 1
	}

	var after *catalog.PlaylistEntry

	if follow >= 0 {
		after = new(catalog.EntryAt(d.list.Tracks, follow))
	}

	editor, ref := d.editor, d.playlist.Ref

	return d.edit(func(ctx context.Context) error {
		return wrapped("move entry", editor.MoveInPlaylist(ctx, ref, entry, after))
	})
}

// positionsAt returns the playlist positions of the entries at places of one of gofi's own
// playlists.
//
// Parameters:
//   - places: the entries' places in the detail.
//
// Returns:
//   - []int: the positions, one for each place with an entry.
func (d *Detail) positionsAt(places []int) []int {
	var positions []int

	for _, at := range places {
		if at < len(d.entries) {
			positions = append(positions, d.entries[at].Position)
		}
	}

	return positions
}

// wrapped returns an error with what failed before it, or nil for no error.
//
// Parameters:
//   - action: what failed, such as remove entry.
//   - err: the failure, or nil.
//
// Returns:
//   - error: the failure with the action before it, or nil.
func wrapped(action string, err error) error {
	if err == nil {
		return nil
	}

	return fmt.Errorf("%s: %w", action, err)
}
