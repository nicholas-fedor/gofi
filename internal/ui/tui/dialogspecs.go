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
	"github.com/nicholas-fedor/gofi/internal/ui/tui/dialog/signin"
	playlistsview "github.com/nicholas-fedor/gofi/internal/ui/tui/view/playlists"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/view/radio"
	sourcesview "github.com/nicholas-fedor/gofi/internal/ui/tui/view/sources"
)

// dialogSpec opens the dialog a view's message asks for, and reports whether the message was such
// an ask.
type dialogSpec func(m *Model, msg tea.Msg) (tea.Cmd, bool)

// deleteCopy starts the delete dialog's title, before the playlist's name, and is its button.
const deleteCopy = "Delete"

// dialogSpecs returns the dialogs the views ask the TUI for, each by the asks it answers.
//
// Returns:
//   - []dialogSpec: the dialogs.
func dialogSpecs() []dialogSpec {
	return []dialogSpec{(*Model).playlistNameAsk, (*Model).stationAsk, (*Model).sourceAsk}
}

// dialogAsk opens the dialog a view's message asks for.
//
// Parameters:
//   - msg: the message.
//
// Returns:
//   - tea.Cmd: the command the dialog starts as it opens, or nil.
//   - bool: whether the message asked for a dialog.
func (m *Model) dialogAsk(msg tea.Msg) (tea.Cmd, bool) {
	for _, spec := range dialogSpecs() {
		if cmd, ok := spec(m, msg); ok {
			return cmd, true
		}
	}

	return nil, false
}

// playlistNameAsk opens the dialogs the Playlists view asks for: the one that names a new
// playlist, the one that renames one, and the question before one is deleted. They change nothing
// while gofi keeps no playlists.
//
// Parameters:
//   - msg: the message.
//
// Returns:
//   - tea.Cmd: always nil, since the dialogs start nothing as they open.
//   - bool: whether the message was such an ask.
func (m *Model) playlistNameAsk(msg tea.Msg) (tea.Cmd, bool) {
	switch msg := msg.(type) {
	case playlistsview.CreateAskMsg:
		m.openNewPlaylist(msg.Request)
	case playlistsview.RenameAskMsg:
		m.openRename(msg.Name)
	case playlistsview.DeleteAskMsg:
		m.openDelete(&msg.Playlist)
	default:
		return nil, false
	}

	return nil, true
}

// stationAsk opens the station dialog the Radio view asks for: the Add station dialog, the Edit
// station dialog of a station, or the Import M3U/PLS dialog. A TUI without a station editor opens
// none of them.
//
// Parameters:
//   - msg: the message.
//
// Returns:
//   - tea.Cmd: nil, as opening starts no command.
//   - bool: whether the message was such an ask.
func (m *Model) stationAsk(msg tea.Msg) (tea.Cmd, bool) {
	editor := m.opts.Radio.Stations

	switch msg := msg.(type) {
	case radio.AddStationAskMsg:
		if editor != nil {
			m.openAddStation(editor)
		}
	case radio.EditStationAskMsg:
		if editor != nil {
			m.openEditStation(&msg.Station)
		}
	case radio.ImportAskMsg:
		if editor != nil {
			m.openStationImport(msg.Stations)
		}
	default:
		return nil, false
	}

	return nil, true
}

// sourceAsk opens the account dialog the Sources view asks for: the add flow of the kind its add
// source menu picked, the sign-in flow of a server, or the edit of a source.
//
// Parameters:
//   - msg: the message.
//
// Returns:
//   - tea.Cmd: the command the flow or dialog starts as it opens, or nil.
//   - bool: whether the message was such an ask.
func (m *Model) sourceAsk(msg tea.Msg) (tea.Cmd, bool) {
	switch msg := msg.(type) {
	case sourcesview.AddMsg:
		return m.openAddFlow(msg.Kind), true
	case signin.AgainMsg:
		return m.withSecrets(signInFlow(msg.Key)), true
	case sourcesview.EditAskMsg:
		return m.openEdit(msg.Key), true
	default:
		return nil, false
	}
}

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
