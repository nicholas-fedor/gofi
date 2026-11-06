// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package tui

import (
	tea "charm.land/bubbletea/v2"

	folderdialog "github.com/nicholas-fedor/gofi/internal/ui/tui/dialog/folder"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/dialog/playlistname"
	tuiview "github.com/nicholas-fedor/gofi/internal/ui/tui/view"
)

// dialogSpec opens the dialog a view's message asks for, and reports whether the message was such
// an ask.
type dialogSpec func(m *Model, msg tea.Msg) (tea.Cmd, bool)

// dialogSpecs returns the dialogs the views ask the TUI for, each by the asks it answers.
//
// Returns:
//   - []dialogSpec: the dialogs.
func dialogSpecs() []dialogSpec {
	return []dialogSpec{
		(*Model).stationAsk, (*Model).sourceAsk,
		(*Model).scrobbleAsk, (*Model).themeAsk,
	}
}

// viewDialogs returns the specs of the dialogs whose packages own them, each opened over the
// views' runtime: the music folders' and the playlists'.
//
// Returns:
//   - []tuiview.DialogSpec: the specs.
func (m *Model) viewDialogs() []tuiview.DialogSpec {
	// A nil library must reach the spec as no library at all.
	var names playlistname.Library

	if m.opts.Playlists != nil {
		names = m.opts.Playlists
	}

	return []tuiview.DialogSpec{folderdialog.Spec, playlistname.Spec(names)}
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

	for _, spec := range m.viewDialogs() {
		opened, cmd, ok := spec(m.viewRuntime(), msg)
		if !ok {
			continue
		}

		if opened == nil || !m.openDialog(opened) {
			return nil, true
		}

		return cmd, true
	}

	return nil, false
}
