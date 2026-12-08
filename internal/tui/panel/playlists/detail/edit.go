// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package detail

import (
	"context"
	"fmt"

	tea "charm.land/bubbletea/v2"

	"github.com/nicholas-fedor/gofi/internal/tui/foundations/ask"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/keymap"
)

// EditedMsg reports how a change to gofi's own playlists went, which the Playlists view reports
// and follows by listing them again.
type EditedMsg struct {
	// Err is why the playlists did not change, or nil.
	Err error
}

// editEntry runs a change to the entry under the cursor.
//
// Parameters:
//   - change: the change, given the entry's position.
//
// Returns:
//   - tea.Cmd: the change, or nil while the cursor is on no entry.
func (d *Detail) editEntry(change func(ctx context.Context, at int) error) tea.Cmd {
	if d.list.Pos.Cursor >= len(d.entries) {
		return nil
	}

	at := d.entries[d.list.Pos.Cursor].Position

	return d.edit(func(ctx context.Context) error { return change(ctx, at) })
}

// editKey handles the keys that edit one of the user's own playlists from its detail.
//
// e asks for the Rename playlist dialog, and X asks before the playlist is deleted. x removes the
// entries the user picked, or the entry under the cursor, at once. J and K move the entry under
// the cursor down and up, and drop the entries picked.
//
// Parameters:
//   - key: the key press.
//
// Returns:
//   - tea.Cmd: the command the key starts, or nil.
//   - bool: whether the key was one of them.
func (d *Detail) editKey(key string) (tea.Cmd, bool) {
	lib, playlist := d.lib, d.playlist

	switch key {
	case keymap.Edit:
		return ask.Ask(ask.RenamePlaylistMsg{Name: playlist.Title}), true
	case keymap.DeletePlaylist, keymap.DeletePlaylistShift:
		return d.askDelete(playlist), true
	case keymap.Remove:
		if positions := d.pickedPositions(); len(positions) > 0 {
			d.list.Selection.Clear()

			return d.edit(func(ctx context.Context) error {
				_, err := lib.Remove(ctx, playlist.Title, positions)

				return wrapped("remove entries", err)
			}), true
		}

		return d.editEntry(func(ctx context.Context, at int) error {
			_, err := lib.Remove(ctx, playlist.Title, []int{at})

			return wrapped("remove entry", err)
		}), true
	case keymap.MoveDown, keymap.MoveDownShift, keymap.MoveUp, keymap.MoveUpShift:
		// The selection is cleared because the move changes the places it records.
		d.list.Selection.Clear()

		return d.moveEntry(key), true
	default:
		return nil, false
	}
}

// moveEntry moves the entry under the cursor one place down or up, with the cursor, unless it is
// already last or first.
//
// Parameters:
//   - key: the key, a move down key or a move up key.
//
// Returns:
//   - tea.Cmd: the move, or nil.
func (d *Detail) moveEntry(key string) tea.Cmd {
	lib := d.lib

	step := 1
	if key == keymap.MoveUp || key == keymap.MoveUpShift {
		step = -1
	}

	to := d.list.Pos.Cursor + step
	if to < 0 || to >= len(d.entries) {
		return nil
	}

	name, from := d.playlist.Title, d.list.Pos.Cursor

	cmd := d.editEntry(func(ctx context.Context, at int) error {
		_, err := lib.Move(ctx, name, at, at+step)

		return wrapped("move entry", err)
	})

	if cmd != nil && from == d.list.Pos.Cursor {
		d.list.Pos.Cursor = to
	}

	return cmd
}

// pickedPositions returns the playlist positions of the entries the user picked.
//
// Returns:
//   - []int: the positions, in the playlist's order, or nil while none is picked.
func (d *Detail) pickedPositions() []int {
	var positions []int

	for _, at := range d.list.PickedPlaces() {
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
//   - err: the error, or nil.
//
// Returns:
//   - error: the wrapped error, or nil.
func wrapped(action string, err error) error {
	if err == nil {
		return nil
	}

	return fmt.Errorf("%s: %w", action, err)
}
