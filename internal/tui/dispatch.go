// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package tui

import (
	tea "charm.land/bubbletea/v2"

	"github.com/nicholas-fedor/gofi/internal/scrobble"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/ask"
	panelview "github.com/nicholas-fedor/gofi/internal/tui/panel/view"
	"github.com/nicholas-fedor/gofi/internal/tui/screen/live"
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
		m.typed, m.view.cover.SearchMsg,
		m.landWarm,
		func(msg tea.Msg) (tea.Cmd, bool) { return m.view.dialogs.Ask(msg, m.width, m.height) },
		m.view.addTo.Land, m.navigate, m.told,
		m.view.cover.SettingsMsg, m.view.tabs.PartsMsg, m.reported, m.liveMsg,
	}
}

// navigate takes the views' asks to show another place: the artist a search found or a favorite
// names, the way back from an artist's albums, a favorite album, another active source, a refresh
// of the active source, and the Settings view's Library section. It also takes the changes the
// Sources view made to the source list.
//
// Parameters:
//   - msg: the message.
//
// Returns:
//   - tea.Cmd: the command the move starts, or nil.
//   - bool: whether the message was such an ask.
func (m *Model) navigate(msg tea.Msg) (tea.Cmd, bool) {
	switch msg := msg.(type) {
	case panelview.OpenArtistMsg:
		return m.openArtist(&msg.Artist), true
	case panelview.CloseArtistMsg:
		return m.leaveArtist(), true
	case panelview.OpenAlbumMsg:
		return m.openAlbum(&msg.Album), true
	case panelview.ActivateSourceMsg:
		return m.activateSource(msg), true
	case panelview.LibrarySettingsMsg:
		return m.view.cover.OpenLibrarySettings(m.width, m.height), true
	case panelview.RefreshMsg:
		return m.refreshSource(), true
	case panelview.SourcesChangedMsg:
		return m.sourcesChanged(msg), true
	default:
		return nil, false
	}
}

// told takes the views' asks that show no other place: a toast, whose failure it logs, a failure
// to log, and a favorite to unmark. It also takes the changes to gofi's own libraries and to where
// credentials go, which it tells every part of.
//
// Parameters:
//   - msg: the message.
//
// Returns:
//   - tea.Cmd: the command the ask starts, or nil.
//   - bool: whether the message was such an ask.
func (m *Model) told(msg tea.Msg) (tea.Cmd, bool) {
	switch msg := msg.(type) {
	case ask.ToastMsg:
		if msg.Err != nil {
			m.log.Warn().Err(msg.Err).Str("toast", msg.Title).Msg("view action failed")
		}

		return m.view.toasts.Push(msg.Kind, msg.Title, msg.Body), true
	case ask.LogMsg:
		m.log.Warn().Err(msg.Err).Msg(msg.Msg)

		return nil, true
	case panelview.UnfavorMsg:
		return m.favorites().Remove(msg.Favorite), true
	case ask.ChangedMsg:
		return m.libraryChanged(msg.Kind), true
	case ask.StoreChangedMsg:
		return m.view.tabs.PartsAll(msg), true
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
	case live.ScrobbleMsg:
		report := scrobble.Report(msg)

		return m.view.toasts.Scrobbled(&m.view.scrobble, &report), true
	case settingsSavedMsg:
		if msg.err != nil {
			m.log.Warn().Err(msg.err).Msg("could not keep the theme")
		}

		return nil, true
	default:
		return nil, false
	}
}
