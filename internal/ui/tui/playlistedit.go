// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package tui

import (
	"context"
	"fmt"

	tea "charm.land/bubbletea/v2"

	"github.com/nicholas-fedor/gofi/internal/library/playlists"
	"github.com/nicholas-fedor/gofi/internal/sources"
	"github.com/nicholas-fedor/gofi/internal/ui/format"
	"github.com/nicholas-fedor/gofi/internal/ui/theme"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/dialog/status"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/keymap"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/toast"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/widget/dialog"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/widget/form"
)

// playlistEditedMsg reports how a change the TUI made to gofi's own playlists went.
type playlistEditedMsg struct {
	// err is why the playlists did not change, or nil.
	err error
}

// Keys and copy of the editing of gofi's own playlists, from the keymap board and the dialog
// boards.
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
	// newPlaylistTitle titles the New playlist dialog.
	newPlaylistTitle = "New playlist"
	// renamePlaylistTitle titles the Rename playlist dialog.
	renamePlaylistTitle = "Rename playlist"
	// createCopy is the New playlist dialog's button.
	createCopy = "Create"
	// deleteCopy starts the delete dialog's title, before the playlist's name, and is its button.
	deleteCopy = "Delete"
	// creatingCopy is the New playlist dialog's status line while it creates. No board shows it.
	creatingCopy = "Creating…"
	// toastEditFailedTitle reports a change to a playlist that did not go through. No board shows
	// it.
	toastEditFailedTitle = "Could not change playlist"
)

// openNewPlaylist opens the New playlist dialog, which creates one of gofi's own playlists and
// then adds to it what a request names, when there is one.
//
// Parameters:
//   - request: what to add to the new playlist, or nil.
func (m *Model) openNewPlaylist(request *addRequest) {
	lib := m.opts.Playlists
	if lib == nil {
		return
	}

	done := func(string) tea.Cmd { return func() tea.Msg { return playlistsChangedMsg{} } }

	if request != nil {
		pending := *request

		done = func(name string) tea.Cmd { return m.addTo(name, pending) }
	}

	m.openDialog(&nameDialog{
		save: func(ctx context.Context, name string) error {
			_, err := lib.Create(ctx, name)

			return wrapped("create playlist", err)
		},
		done: done, run: m.run, status: form.Status{Text: "", Tone: form.ToneNone}, title: newPlaylistTitle,
		action: createCopy, busy: creatingCopy, name: form.NewInput(""),
		focus: form.Focus{At: nameFieldControl, Count: nameControls}, gen: 0,
	})
}

// openRename opens the Rename playlist dialog of one of gofi's own playlists, with its name in
// the field.
//
// Parameters:
//   - name: the playlist's name.
func (m *Model) openRename(name string) {
	lib := m.opts.Playlists
	if lib == nil {
		return
	}

	m.openDialog(&nameDialog{
		save: func(ctx context.Context, newName string) error {
			_, err := lib.Rename(ctx, name, newName)

			return wrapped("rename playlist", err)
		},
		done: func(string) tea.Cmd { return func() tea.Msg { return playlistsChangedMsg{} } },
		run:  m.run, status: form.Status{Text: "", Tone: form.ToneNone}, title: renamePlaylistTitle,
		action: dialog.SaveCopy, busy: status.SavingCopy, name: form.NewInput(name),
		focus: form.Focus{At: nameFieldControl, Count: nameControls}, gen: 0,
	})
}

// openDelete opens the dialog that asks before one of gofi's own playlists is deleted, which
// names its track count, 0 tracks for an empty one, and its length.
//
// Parameters:
//   - playlist: the playlist's row.
func (m *Model) openDelete(playlist *sources.Album) {
	lib := m.opts.Playlists
	if lib == nil {
		return
	}

	name := playlist.Title
	line := format.Join(format.Plural(playlist.Tracks, trackNoun), playlistLength(playlist.Duration))

	m.openDialog(panelConfirm{settingsConfirm: newSettingsConfirm(deleteCopy+" "+name, deleteCopy, []confirmLine{
		{text: line, tone: theme.TextMuted},
	}, func() tea.Cmd {
		return m.editPlaylists(func(ctx context.Context) error {
			_, err := lib.Delete(ctx, name)

			return wrapped("delete playlist", err)
		})
	})})
}

// editPlaylists runs a change to gofi's own playlists outside the update loop.
//
// Parameters:
//   - change: the change.
//
// Returns:
//   - tea.Cmd: the change, which delivers a playlistEditedMsg.
func (m *Model) editPlaylists(change func(ctx context.Context) error) tea.Cmd {
	return m.run(func(ctx context.Context) tea.Msg {
		return playlistEditedMsg{err: change(ctx)}
	})
}

// landEdited takes in a change to gofi's own playlists: the Playlists view lists them again, or
// a toast says the change failed.
//
// Parameters:
//   - msg: how the change went.
//
// Returns:
//   - tea.Cmd: the commands that list the playlists again, or the toast's timer.
func (m *Model) landEdited(msg *playlistEditedMsg) tea.Cmd {
	if msg.err != nil {
		m.log.Warn().Err(msg.err).Msg("could not change the playlist")

		return tea.Batch(m.view.toasts.Push(toast.Error, toastEditFailedTitle, toast.LogBody), m.playlistsChanged())
	}

	return m.playlistsChanged()
}

// ownListKey handles the keys that edit gofi's own playlists on the Playlists view's list: n
// opens the New playlist dialog, e the Rename playlist dialog of the playlist under the cursor,
// and x the dialog that asks before it is deleted. Favorites and Recently played are neither
// renamed nor deleted.
//
// Parameters:
//   - key: the key press.
//
// Returns:
//   - bool: whether the key was one of them.
func (m *Model) ownListKey(key string) bool {
	if !m.editsOwnList() {
		return false
	}

	playlist, own := m.ownListRow()

	switch {
	case key == newPlaylistKey:
		m.openNewPlaylist(nil)
	case key == renamePlaylistKey && own:
		m.openRename(playlist.Title)
	case key == removeKey && own:
		m.openDelete(&playlist)
	case key == renamePlaylistKey, key == removeKey:
		// Favorites, Recently played and the row that creates a playlist keep their names.
	default:
		return false
	}

	return true
}

// editsOwnList reports whether the Playlists view lists gofi's own lists, with no detail open,
// while gofi keeps them, so its keys edit them.
//
// Returns:
//   - bool: whether it does.
func (m *Model) editsOwnList() bool {
	lists := m.view.lists

	return lists.key == ownName && lists.shelf.detail == nil && m.opts.Playlists != nil
}

// ownListRow returns the playlist of the user's under the cursor of the list of gofi's own lists.
//
// Returns:
//   - sources.Album: the playlist's row.
//   - bool: whether the cursor is on one of the user's playlists, rather than on Favorites,
//     Recently played or the row that creates a playlist.
func (m *Model) ownListRow() (sources.Album, bool) {
	lists := m.view.lists

	playlist, ok := lists.shelf.albums.Row(lists.shelf.albumList.Cursor)

	return playlist, ok && !builtIn(playlist.Ref)
}

// ownDetailKey handles the keys of a detail of gofi's own lists: on one of the user's playlists,
// e opens the Rename playlist dialog, x removes the entry under the cursor at once, J and K move
// it down and up, and X asks before the playlist is deleted, and on Favorites, x removes the
// favorite under the cursor at once. Enter on a row of Favorites or Recently played plays it, or
// opens the album or artist it is.
//
// Parameters:
//   - key: the key press.
//
// Returns:
//   - tea.Cmd: the command the key starts, or nil.
//   - bool: whether the key was one of them.
func (m *Model) ownDetailKey(key string) (tea.Cmd, bool) {
	detail := m.view.lists.shelf.detail

	switch {
	case detail == nil:
		return nil, false
	case detail.builtin() != "":
		return m.builtinKey(detail, key)
	case !detail.own() || m.opts.Playlists == nil:
		return nil, false
	default:
		return m.ownEditKey(detail, key)
	}
}

// ownEditKey handles the keys that edit one of the user's own playlists from its detail: e opens
// the Rename playlist dialog, X asks before it is deleted, x removes the entry under the cursor
// at once, and J and K move it down and up.
//
// Parameters:
//   - detail: the playlist's detail.
//   - key: the key press.
//
// Returns:
//   - tea.Cmd: the command the key starts, or nil.
//   - bool: whether the key was one of them.
func (m *Model) ownEditKey(detail *albumDetailState, key string) (tea.Cmd, bool) {
	lib, name := m.opts.Playlists, detail.album.Title

	switch key {
	case renamePlaylistKey:
		m.openRename(name)

		return nil, true
	case deletePlaylistKey, deletePlaylistShiftKey:
		m.openDelete(&detail.album)

		return nil, true
	case removeKey:
		return m.editEntry(detail, func(ctx context.Context, at int) error {
			_, err := lib.Remove(ctx, name, []int{at})

			return wrapped("remove entry", err)
		}), true
	case keymap.MoveDown, keymap.MoveDownShift, keymap.MoveUp, keymap.MoveUpShift:
		return m.moveEntry(detail, lib, key), true
	default:
		return nil, false
	}
}

// moveEntry moves the entry under the cursor of a playlist's detail one place down or up, with
// the cursor, unless it is already last or first.
//
// Parameters:
//   - detail: the detail.
//   - lib: gofi's own playlists.
//   - key: the key, a moveDown key or a moveUp key.
//
// Returns:
//   - tea.Cmd: the move, or nil.
func (m *Model) moveEntry(detail *albumDetailState, lib *playlists.Library, key string) tea.Cmd {
	step := 1
	if key == keymap.MoveUp || key == keymap.MoveUpShift {
		step = -1
	}

	to := detail.pos.Cursor + step
	if to < 0 || to >= len(detail.entries) {
		return nil
	}

	name, from := detail.album.Title, detail.pos.Cursor

	cmd := m.editEntry(detail, func(ctx context.Context, at int) error {
		_, err := lib.Move(ctx, name, at, at+step)

		return wrapped("move entry", err)
	})

	if cmd != nil && from == detail.pos.Cursor {
		detail.pos.Cursor = to
	}

	return cmd
}

// editEntry runs a change to the entry under the cursor of a playlist's detail.
//
// Parameters:
//   - detail: the detail.
//   - change: the change, given the entry's position.
//
// Returns:
//   - tea.Cmd: the change, or nil while the cursor is on no entry.
func (m *Model) editEntry(detail *albumDetailState, change func(ctx context.Context, at int) error) tea.Cmd {
	if detail.pos.Cursor >= len(detail.entries) {
		return nil
	}

	at := detail.entries[detail.pos.Cursor].Position

	return m.editPlaylists(func(ctx context.Context) error { return change(ctx, at) })
}

// wrapped returns an error with what failed before it, or nil for no error.
//
// Parameters:
//   - action: what failed, such as create playlist.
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

// playlistsViewKey hands a key press of the Playlists view to the keys that edit gofi's own lists,
// and then to its grid.
//
// Parameters:
//   - key: the key press.
//
// Returns:
//   - tea.Cmd: the command the key starts, or nil.
//   - bool: whether the view took the key.
func (m *Model) playlistsViewKey(key string) (tea.Cmd, bool) {
	if m.ownListKey(key) {
		return nil, true
	}

	if cmd, ok := m.ownDetailKey(key); ok {
		return cmd, true
	}

	return m.gridKey(key)
}
