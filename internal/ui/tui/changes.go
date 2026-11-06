// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package tui

import (
	tea "charm.land/bubbletea/v2"

	"github.com/nicholas-fedor/gofi/internal/changes"
	sourcesview "github.com/nicholas-fedor/gofi/internal/ui/tui/view/sources"
)

// playlistsChangedMsg reports that a command changed gofi's own playlists, such as gofi playlist
// add over the socket. The Playlists view then lists them again while it shows them.
type playlistsChangedMsg struct{}

// stationsChangedMsg reports that a gofi radio command changed the stations while the TUI runs.
// The Radio view then lists them again.
type stationsChangedMsg struct{}

// historyChangedMsg reports that the history changed, because a play counted or gofi history clear
// cleared it. An open Recently played detail then lists the plays again.
type historyChangedMsg struct{}

// messageOf returns the message a change made outside the TUI hands the program.
//
// Parameters:
//   - change: the change, as a [changes.Bus] delivers it.
//
// Returns:
//   - tea.Msg: the message, or nil for a change of no kind the TUI knows.
//
//nolint:cyclop,ireturn // One case per change kind, each a message of its own type, as bubbletea takes them.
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
	case changes.KindScrobble:
		return scrobbleStatusMsg(change.Scrobble)
	default:
		return nil
	}
}
