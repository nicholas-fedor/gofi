// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package tui

import (
	tea "charm.land/bubbletea/v2"

	accountdialog "github.com/nicholas-fedor/gofi/internal/ui/tui/dialog/account"
	confirmdialog "github.com/nicholas-fedor/gofi/internal/ui/tui/dialog/confirm"
	folderdialog "github.com/nicholas-fedor/gofi/internal/ui/tui/dialog/folder"
	keyringdialog "github.com/nicholas-fedor/gofi/internal/ui/tui/dialog/keyring"
	lastfmdialog "github.com/nicholas-fedor/gofi/internal/ui/tui/dialog/lastfm"
	listenbrainzdialog "github.com/nicholas-fedor/gofi/internal/ui/tui/dialog/listenbrainz"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/dialog/playlistname"
	stationdialog "github.com/nicholas-fedor/gofi/internal/ui/tui/dialog/station"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/dialog/stationimport"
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
		(*Model).themeAsk,
	}
}

// viewDialogs returns the specs of the dialogs whose packages own them, each opened over the
// views' runtime: the secrets gate, the confirmation, and the sources', the scrobbling services',
// the music folders', the playlists' and the stations' dialogs.
//
// Returns:
//   - []tuiview.DialogSpec: the specs.
func (m *Model) viewDialogs() []tuiview.DialogSpec {
	// A nil library must reach the spec as no library at all.
	var names playlistname.Library

	if m.opts.Playlists != nil {
		names = m.opts.Playlists
	}

	// A nil editor must reach the specs as no stations at all.
	var kept stationdialog.Stations

	var importer stationimport.Importer

	if editor := m.opts.Radio.Stations; editor != nil {
		kept, importer = editor, editor
	}

	gate := keyringdialog.Deps{Keeper: m.opts.Secrets, Refused: m.refuseFlow}

	linker := m.opts.Hooks.Scrobble

	accounts := accountdialog.Deps{
		Parent: nil, Accounts: m.opts.SignIn, Logins: m.view.sources.YouTubeLogin, Tools: m.opts.YouTube,
		Listed: func(key string) bool {
			_, ok := m.lineup.ByKey(key)

			return ok
		},
		Run: nil, Now: nil,
	}

	return []tuiview.DialogSpec{
		keyringdialog.Spec(gate), accountdialog.Spec(accounts), confirmdialog.Spec(), lastfmdialog.Spec(linker),
		listenbrainzdialog.Spec(linker),
		folderdialog.Spec(), playlistname.Spec(names), stationdialog.Spec(kept),
		stationimport.Spec(importer),
	}
}

// dialogLand takes in an outcome of the dialogs whose packages own them, whether the dialog still
// shows or not.
//
// Parameters:
//   - msg: the message.
//
// Returns:
//   - tea.Cmd: the command the outcome starts, or nil.
//   - bool: whether the message was such an outcome.
func (m *Model) dialogLand(msg tea.Msg) (tea.Cmd, bool) {
	for _, spec := range m.viewDialogs() {
		if spec.Land == nil {
			continue
		}

		if cmd, ok := spec.Land(m.viewRuntime(), msg); ok {
			return cmd, true
		}
	}

	return nil, false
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
		opened, cmd, ok := spec.Open(m.viewRuntime(), msg)
		if !ok {
			continue
		}

		if opened != nil && !m.openDialog(opened) {
			return nil, true
		}

		return cmd, true
	}

	return nil, false
}
