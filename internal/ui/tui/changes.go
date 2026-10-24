// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package tui

import (
	tea "charm.land/bubbletea/v2"

	"github.com/nicholas-fedor/gofi/internal/changes"
	sourcesview "github.com/nicholas-fedor/gofi/internal/ui/tui/view/sources"
)

// messageOf returns the message a change made outside the TUI hands the program.
//
// Parameters:
//   - change: the change, as a [changes.Hub] tells it.
//
// Returns:
//   - tea.Msg: the message, or nil for a change of no kind the TUI knows.
//
//nolint:ireturn // Each change is a message of its own type, as bubbletea takes them.
func messageOf(change changes.Change) tea.Msg {
	switch change.Kind {
	case changes.KindFavorites:
		return favoritesChangedMsg{}
	case changes.KindHistory:
		return historyChangedMsg{}
	case changes.KindPlaylists:
		return playlistsChangedMsg{}
	case changes.KindStations:
		return stationsChangedMsg{}
	case changes.KindProgress:
		return scanProgressMsg{percent: change.Percent, running: change.Running}
	case changes.KindScanned:
		return libraryScannedMsg{err: nil, changed: change.Changed}
	case changes.KindSearch:
		return sourcesview.SearchMsg{Err: nil, Key: change.Key, On: change.On}
	case changes.KindWatch:
		return libraryWatchMsg{status: change.Watch}
	default:
		return nil
	}
}

// sendChanges returns the send a [changes.Hub] hands each change to: it hands the change's
// message to send, and drops a change of no kind the TUI knows.
//
// Parameters:
//   - send: hands a message to the program, or to the router of gofi serve's terminals.
//
// Returns:
//   - func(changes.Change): the hub's send.
func sendChanges(send func(tea.Msg)) func(changes.Change) {
	return func(change changes.Change) {
		if msg := messageOf(change); msg != nil {
			send(msg)
		}
	}
}
