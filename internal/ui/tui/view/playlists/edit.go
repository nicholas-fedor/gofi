// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package playlists

import (
	"context"
	"fmt"

	tea "charm.land/bubbletea/v2"

	"github.com/nicholas-fedor/gofi/internal/media"
	"github.com/nicholas-fedor/gofi/internal/sources"
	"github.com/nicholas-fedor/gofi/internal/sources/gofi"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/keymap"
)

// CreateAskMsg asks the caller to open the New playlist dialog, which creates one of gofi's own
// playlists and then adds to it what a request names, when there is one.
type CreateAskMsg struct {
	// Request is what to add to the new playlist, or nil.
	Request *AddRequest
}

// RenameAskMsg asks the caller to open the Rename playlist dialog of one of gofi's own playlists.
type RenameAskMsg struct {
	// Name is the playlist's name.
	Name string
}

// DeleteAskMsg asks the caller to open the dialog that asks before one of gofi's own playlists is
// deleted, which deletes it through [State.Delete].
type DeleteAskMsg struct {
	// Playlist is the playlist's row, whose track count and length the dialog names.
	Playlist media.Album
}

// Keys of the editing of gofi's own playlists, from the keymap board.
const (
	// newPlaylistKey opens the New playlist dialog on the Playlists view of gofi's own playlists.
	newPlaylistKey = "n"
	// renamePlaylistKey opens the Rename playlist dialog of the playlist under the cursor, or of
	// the playlist the detail shows.
	renamePlaylistKey = "e"
	// removeKey deletes the playlist under the cursor of the list, asking first, or removes the
	// entry under the cursor of a playlist's detail, or the favorite under the cursor of
	// Favorites.
	removeKey = "x"
	// deletePlaylistKey deletes the playlist the detail shows, asking first.
	deletePlaylistKey = "X"
	// deletePlaylistShiftKey is deletePlaylistKey as a terminal reports it without its text.
	deletePlaylistShiftKey = "shift+x"
)

// Delete deletes one of gofi's own playlists, as the dialog that asks first confirms.
//
// Parameters:
//   - name: the playlist's name.
//
// Returns:
//   - tea.Cmd: the change, which delivers an EditedMsg, or nil while gofi keeps no playlists.
func (s *State) Delete(name string) tea.Cmd {
	lib := s.deps.Library
	if lib == nil {
		return nil
	}

	return s.edit(func(ctx context.Context) error {
		_, err := lib.Delete(ctx, name)

		return wrapped("delete playlist", err)
	})
}

// edit runs a change to gofi's own playlists outside the update loop.
//
// Parameters:
//   - change: the change.
//
// Returns:
//   - tea.Cmd: the change, which delivers an EditedMsg.
func (s *State) edit(change func(ctx context.Context) error) tea.Cmd {
	return s.deps.Run(func(ctx context.Context) tea.Msg {
		return EditedMsg{Err: change(ctx)}
	})
}

// editEntry runs a change to the entry under the cursor of a playlist's detail.
//
// Parameters:
//   - change: the change, given the entry's position.
//
// Returns:
//   - tea.Cmd: the change, or nil while the cursor is on no entry.
func (s *State) editEntry(change func(ctx context.Context, at int) error) tea.Cmd {
	detail := s.detail
	if detail.list.Pos.Cursor >= len(detail.entries) {
		return nil
	}

	at := detail.entries[detail.list.Pos.Cursor].Position

	return s.edit(func(ctx context.Context) error { return change(ctx, at) })
}

// editKey handles the keys that edit one of the user's own playlists from its detail: e asks for
// the Rename playlist dialog, X asks before it is deleted, x removes the entry under the cursor
// at once, and J and K move it down and up.
//
// Parameters:
//   - key: the key press.
//
// Returns:
//   - tea.Cmd: the command the key starts, or nil.
//   - bool: whether the key was one of them.
func (s *State) editKey(key string) (tea.Cmd, bool) {
	lib, playlist := s.deps.Library, s.detail.album

	switch key {
	case renamePlaylistKey:
		return ask(RenameAskMsg{Name: playlist.Title}), true
	case deletePlaylistKey, deletePlaylistShiftKey:
		return ask(DeleteAskMsg{Playlist: playlist}), true
	case removeKey:
		return s.editEntry(func(ctx context.Context, at int) error {
			_, err := lib.Remove(ctx, playlist.Title, []int{at})

			return wrapped("remove entry", err)
		}), true
	case keymap.MoveDown, keymap.MoveDownShift, keymap.MoveUp, keymap.MoveUpShift:
		return s.moveEntry(key), true
	default:
		return nil, false
	}
}

// listKey handles the keys that edit gofi's own playlists on the view's list: n asks for the New
// playlist dialog, e for the Rename playlist dialog of the playlist under the cursor, and x for
// the dialog that asks before it is deleted. Favorites and Recently played are neither renamed
// nor deleted.
//
// Parameters:
//   - key: the key press.
//
// Returns:
//   - tea.Cmd: the ask, or nil.
//   - bool: whether the key was one of them.
func (s *State) listKey(key string) (tea.Cmd, bool) {
	if !s.editsList() {
		return nil, false
	}

	playlist, own := s.ownRow()

	switch {
	case key == newPlaylistKey:
		return ask(CreateAskMsg{Request: nil}), true
	case key == renamePlaylistKey && own:
		return ask(RenameAskMsg{Name: playlist.Title}), true
	case key == removeKey && own:
		return ask(DeleteAskMsg{Playlist: playlist}), true
	case key == renamePlaylistKey, key == removeKey:
		// Favorites, Recently played and the row that creates a playlist keep their names.
		return nil, true
	default:
		return nil, false
	}
}

// editsList reports whether the view lists gofi's own lists, with no detail open, while gofi
// keeps them, so its keys edit them.
//
// Returns:
//   - bool: whether it does.
func (s *State) editsList() bool {
	return s.key == sources.PlaylistsKey && s.detail == nil && s.deps.Library != nil
}

// ownRow returns the playlist of the user's under the cursor of the list of gofi's own lists.
//
// Returns:
//   - media.Album: the playlist's row.
//   - bool: whether the cursor is on one of the user's playlists, rather than on Favorites,
//     Recently played or the row that creates a playlist.
func (s *State) ownRow() (media.Album, bool) {
	playlist, ok := s.playlists.Row(s.list.Cursor)

	return playlist, ok && !gofi.BuiltIn(playlist.Ref)
}

// moveEntry moves the entry under the cursor of a playlist's detail one place down or up, with
// the cursor, unless it is already last or first.
//
// Parameters:
//   - key: the key, a move down key or a move up key.
//
// Returns:
//   - tea.Cmd: the move, or nil.
func (s *State) moveEntry(key string) tea.Cmd {
	detail, lib := s.detail, s.deps.Library

	step := 1
	if key == keymap.MoveUp || key == keymap.MoveUpShift {
		step = -1
	}

	to := detail.list.Pos.Cursor + step
	if to < 0 || to >= len(detail.entries) {
		return nil
	}

	name, from := detail.album.Title, detail.list.Pos.Cursor

	cmd := s.editEntry(func(ctx context.Context, at int) error {
		_, err := lib.Move(ctx, name, at, at+step)

		return wrapped("move entry", err)
	})

	if cmd != nil && from == detail.list.Pos.Cursor {
		detail.list.Pos.Cursor = to
	}

	return cmd
}

// ask returns the command that asks the caller for what msg names.
//
// Parameters:
//   - msg: the ask.
//
// Returns:
//   - tea.Cmd: the command, which delivers msg.
func ask(msg tea.Msg) tea.Cmd {
	return func() tea.Msg { return msg }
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
