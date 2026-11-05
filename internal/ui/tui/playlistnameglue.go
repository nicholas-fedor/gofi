// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package tui

import (
	"context"
	"fmt"

	tea "charm.land/bubbletea/v2"

	"github.com/nicholas-fedor/gofi/internal/media"
	"github.com/nicholas-fedor/gofi/internal/ui/format"
	"github.com/nicholas-fedor/gofi/internal/ui/theme"
	confirmdialog "github.com/nicholas-fedor/gofi/internal/ui/tui/dialog/confirm"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/dialog/playlistname"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/toast"
	playlistsview "github.com/nicholas-fedor/gofi/internal/ui/tui/view/playlists"
)

// Copy of the dialogs and toasts of gofi's own playlists, from the dialog boards.
const (
	// deleteCopy starts the delete dialog's title, before the playlist's name, and is its button.
	deleteCopy = "Delete"
	// toastEditFailedTitle reports a change to a playlist that did not go through. No board shows
	// it.
	toastEditFailedTitle = "Could not change playlist"
)

// openNewPlaylist opens the New playlist dialog, which creates one of gofi's own playlists and
// then adds to it what a request names, when there is one.
//
// Parameters:
//   - request: what to add to the new playlist, or nil.
func (m *Model) openNewPlaylist(request *playlistsview.AddRequest) {
	lib := m.opts.Playlists
	if lib == nil {
		return
	}

	done := func(string) tea.Cmd { return func() tea.Msg { return playlistsChangedMsg{} } }

	if request != nil {
		pending := *request

		done = func(name string) tea.Cmd { return m.view.addTo.Add(name, pending) }
	}

	m.openDialog(playlistname.NewCreate(playlistname.Deps{
		Save: func(ctx context.Context, name string) error {
			_, err := lib.Create(ctx, name)

			return wrapped("create playlist", err)
		},
		Done: done, Run: m.run,
	}))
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

	m.openDialog(playlistname.NewRename(playlistname.Deps{
		Save: func(ctx context.Context, newName string) error {
			_, err := lib.Rename(ctx, name, newName)

			return wrapped("rename playlist", err)
		},
		Done: func(string) tea.Cmd { return func() tea.Msg { return playlistsChangedMsg{} } },
		Run:  m.run,
	}, name))
}

// openDelete opens the dialog that asks before one of gofi's own playlists is deleted. The dialog
// names the playlist's track count, 0 tracks for an empty one, and its length.
//
// Parameters:
//   - playlist: the playlist's row.
func (m *Model) openDelete(playlist *media.Album) {
	if m.opts.Playlists == nil {
		return
	}

	row := *playlist
	title := deleteCopy + " " + row.Title
	line := format.Join(format.Tracks(row.Tracks), playlistsview.LengthText(row.Duration))

	m.openDialog(confirmdialog.Panel{Dialog: confirmdialog.New(title, deleteCopy, []confirmdialog.Line{
		{Text: line, Tone: theme.TextMuted},
	}, func() tea.Cmd { return m.view.lists.Delete(&row) })})
}

// landEdited takes in a change the Playlists view made to gofi's own playlists: the view lists
// them again, or a toast says the change failed.
//
// Parameters:
//   - msg: how the change went.
//
// Returns:
//   - tea.Cmd: the commands that list the playlists again, or the toast's timer.
func (m *Model) landEdited(msg *playlistsview.EditedMsg) tea.Cmd {
	if msg.Err != nil {
		m.log.Warn().Err(msg.Err).Msg("could not change the playlist")

		return tea.Batch(m.view.toasts.Push(toast.Error, toastEditFailedTitle, toast.LogBody), m.playlistsChanged())
	}

	return m.playlistsChanged()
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
