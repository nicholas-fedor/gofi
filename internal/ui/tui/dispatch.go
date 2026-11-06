// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package tui

import (
	tea "charm.land/bubbletea/v2"

	tuiview "github.com/nicholas-fedor/gofi/internal/ui/tui/view"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/widget/detail"
)

// part takes a message the TUI dispatches, and reports whether it took it.
type part func(msg tea.Msg) (tea.Cmd, bool)

// dispatch offers a message to the TUI's parts in turn, and stops at the first that takes it. The
// order decides which part a message reaches when several would take it. The parts come in this
// order:
//   - the pictures and the pointer.
//   - the dialogs and the help overlay.
//   - the typing in the Settings view and the Search view.
//   - the views and the art tiles.
//   - what follows the program's live inputs.
//
// Parameters:
//   - msg: the message.
//
// Returns:
//   - tea.Cmd: the command the message starts, or nil.
//   - bool: whether a part took the message. The update handles a message no part takes on its
//     own.
func (m *Model) dispatch(msg tea.Msg) (tea.Cmd, bool) {
	for _, take := range m.parts() {
		if cmd, ok := take(msg); ok {
			return cmd, true
		}
	}

	return nil, false
}

// parts returns the TUI's parts in the order they are offered a message. Each reads
// the model's fields as it runs, so a view a part before it opened or closed is the one it sees.
//
// Returns:
//   - []part: the parts.
func (m *Model) parts() []part {
	return []part{
		m.graphicsMsg, m.mouseMsg, m.flowMsg,
		func(msg tea.Msg) (tea.Cmd, bool) { return nil, m.helpMsg(msg) },
		m.settingsTyping, m.searchMsg,
		func(msg tea.Msg) (tea.Cmd, bool) { return m.view.sources.Update(msg) },
		m.landWarm,
		func(msg tea.Msg) (tea.Cmd, bool) { return m.view.detail.Update(msg) },
		m.albumsMsg, m.playlistsMsg, m.navigate, m.sourcesAsk,
		m.settingsMsg, m.radioMsg, m.view.partsMsg, m.artMsg, m.reported, m.liveMsg,
	}
}

// navigate takes the views' asks of the TUI: the way back from the album and playlist details, the
// artist a search found or a favorite names, another active source, and a toast, whose failure
// it logs.
//
// Parameters:
//   - msg: the message.
//
// Returns:
//   - tea.Cmd: the command the move starts, or nil.
//   - bool: whether the message was such an ask.
func (m *Model) navigate(msg tea.Msg) (tea.Cmd, bool) {
	switch msg := msg.(type) {
	case detail.BackMsg:
		m.view.closeDetail()

		return nil, true
	case tuiview.OpenArtistMsg:
		return m.openArtist(&msg.Artist), true
	case tuiview.ActivateSourceMsg:
		return m.activateSource(msg), true
	case tuiview.ToastMsg:
		if msg.Err != nil {
			m.log.Warn().Err(msg.Err).Str("toast", msg.Title).Msg("view action failed")
		}

		return m.view.toasts.Push(msg.Kind, msg.Title, msg.Body), true
	default:
		return nil, false
	}
}

// reported takes the reports of calls the TUI made for itself: the scrobbling services' status,
// which the Now playing view shows, and the outcome of keeping a theme, whose failure is logged.
//
// Parameters:
//   - msg: the message.
//
// Returns:
//   - tea.Cmd: the command the report starts, or nil.
//   - bool: whether the message was such a report.
func (m *Model) reported(msg tea.Msg) (tea.Cmd, bool) {
	switch msg := msg.(type) {
	case scrobbleStatusMsg:
		return m.scrobbled(&msg), true
	case settingsSavedMsg:
		if msg.err != nil {
			m.log.Warn().Err(msg.err).Msg("could not keep the theme")
		}

		return nil, true
	default:
		return nil, false
	}
}
