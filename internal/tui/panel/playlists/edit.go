// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package playlists

import (
	"context"
	"fmt"

	tea "charm.land/bubbletea/v2"

	"github.com/nicholas-fedor/gofi/internal/catalog"
	"github.com/nicholas-fedor/gofi/internal/format"
	"github.com/nicholas-fedor/gofi/internal/library"
	"github.com/nicholas-fedor/gofi/internal/source"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/ask"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/keymap"
	"github.com/nicholas-fedor/gofi/internal/tui/panel/playlists/detail"
)

// askDelete asks before a playlist is deleted: one of gofi's own, or one its source lets the user
// delete.
//
// The question shows the playlist's track count, 0 tracks for an empty one, and its length.
//
// Parameters:
//   - playlist: the playlist's row.
//
// Returns:
//   - tea.Cmd: the ask.
func (s *State) askDelete(playlist catalog.Playlist) tea.Cmd {
	return ask.Ask(ask.DeletePlaylistMsg{
		Delete: func() tea.Cmd { return s.delete(&playlist) }, Title: playlist.Title,
		Details: format.Join(format.Tracks(playlist.Count), format.Minutes(playlist.Duration)),
	})
}

// delete deletes a playlist, as the dialog that asks first confirms: through its source's editor,
// or from gofi's own playlists.
//
// gofi's library refuses a playlist whose count changed after the dialog showed it.
//
// Parameters:
//   - playlist: the playlist's row, as the dialog showed it.
//
// Returns:
//   - tea.Cmd: the change, which delivers a [detail.EditedMsg], or nil while gofi keeps no
//     playlists.
func (s *State) delete(playlist *catalog.Playlist) tea.Cmd {
	ref, count := playlist.Ref, playlist.Count

	if src, ok := s.sourceOf(playlist.Source); ok && src.Editor != nil {
		editor := src.Editor

		return s.edit(func(ctx context.Context) error {
			err := editor.DeletePlaylist(ctx, ref)
			if err != nil {
				return fmt.Errorf("delete playlist: %w", err)
			}

			return nil
		})
	}

	lib := s.deps.Library
	if lib == nil {
		return nil
	}

	return s.edit(func(ctx context.Context) error {
		id, err := library.ParseRef(ref)
		if err == nil {
			_, err = lib.Delete(ctx, id, count)
		}

		if err != nil {
			return fmt.Errorf("delete playlist: %w", err)
		}

		return nil
	})
}

// edit runs a change to gofi's own playlists outside the update loop.
//
// Parameters:
//   - change: the change.
//
// Returns:
//   - tea.Cmd: the change, which delivers a [detail.EditedMsg].
func (s *State) edit(change func(ctx context.Context) error) tea.Cmd {
	return s.rt.Run(func(ctx context.Context) tea.Msg {
		return detail.EditedMsg{Err: change(ctx)}
	})
}

// editableRow returns the playlist under the cursor that the user can rename and delete.
//
// Returns:
//   - catalog.Playlist: the playlist.
//   - bool: whether the cursor is on one of the user's own playlists, rather than on Favorites,
//     Recently played or the row that creates a playlist, or on a source's playlist that its
//     source lets the user change.
func (s *State) editableRow() (catalog.Playlist, bool) {
	playlist, ok := s.playlists.Focused()
	if !ok {
		return playlist, false
	}

	editable := playlist.Editable()
	if s.key == source.PlaylistsKey {
		editable = !library.BuiltIn(playlist.Ref)
	}

	return playlist, editable
}

// editsList reports whether the view lists playlists it changes with no detail open: gofi's own
// lists while gofi keeps them, or a source's playlists through its editor.
//
// Then its keys edit them.
//
// Returns:
//   - bool: whether it does.
func (s *State) editsList() bool {
	if s.detail != nil {
		return false
	}

	return (s.key == source.PlaylistsKey && s.deps.Library != nil) || s.editor != nil
}

// listKey handles the keys that edit the playlists on the view's list: gofi's own lists, or a
// source's playlists through its editor. n asks for the New
// playlist dialog. e asks for the Rename playlist dialog of the playlist under the cursor, and x
// for the dialog that asks before it is deleted. Favorites, Recently played and a read-only
// playlist are neither renamed nor deleted.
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

	playlist, editable := s.editableRow()

	switch {
	case key == keymap.New:
		return s.newAsk(), true
	case key == keymap.Edit && editable:
		return s.renameAsk(&playlist), true
	case key == keymap.Remove && editable:
		return s.askDelete(playlist), true
	case key == keymap.Edit, key == keymap.Remove:
		// Favorites, Recently played, a read-only playlist and the row that creates a playlist keep
		// their names.
		return nil, true
	default:
		return nil, false
	}
}

// newAsk asks for the New playlist dialog of the listed source: one of gofi's own playlists, or
// one the source's editor creates.
//
// Returns:
//   - tea.Cmd: the ask.
func (s *State) newAsk() tea.Cmd {
	msg := ask.NewPlaylistMsg{Create: nil, Then: nil}

	if editor := s.editor; editor != nil {
		msg.Create = func(ctx context.Context, name string) error {
			_, err := editor.CreatePlaylist(ctx, name, nil)

			return err //nolint:wrapcheck // The dialog says what failed.
		}
	}

	return ask.Ask(msg)
}

// renameAsk asks for the Rename playlist dialog of a playlist of the listed source.
//
// Parameters:
//   - playlist: the playlist.
//
// Returns:
//   - tea.Cmd: the ask.
func (s *State) renameAsk(playlist *catalog.Playlist) tea.Cmd {
	msg := ask.RenamePlaylistMsg{Rename: nil, Name: playlist.Title}

	if editor, ref := s.editor, playlist.Ref; editor != nil {
		msg.Rename = func(ctx context.Context, name string) error {
			return editor.RenamePlaylist(ctx, ref, name)
		}
	}

	return ask.Ask(msg)
}
