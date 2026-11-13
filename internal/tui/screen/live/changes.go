// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package live

import (
	tea "charm.land/bubbletea/v2"

	"github.com/nicholas-fedor/gofi/internal/changes"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/ask"
)

// SearchMsg reports that a gofi source command put a source in search or took it out.
type SearchMsg struct {
	// Key is the source.
	Key string
	// On reports whether a search of every source asks it now.
	On bool
}

// messageOf returns the message a change made outside the TUI hands the program.
//
// Parameters:
//   - change: the change, as a [changes.Bus] delivers it.
//
// Returns:
//   - tea.Msg: the message, or nil for a change of no kind the TUI knows.
//
//nolint:ireturn // One case per change kind, each a message of its own type, as bubbletea takes them.
func messageOf(change *changes.Change) tea.Msg {
	switch change.Kind {
	case changes.KindFavorites, changes.KindHistory, changes.KindPlaylists, changes.KindStations:
		return ask.ChangedMsg{Kind: change.Kind}
	case changes.KindProgress:
		return ask.ScanProgressMsg{Percent: change.Percent, Running: change.Running}
	case changes.KindScanned:
		return ask.ScannedMsg{Err: nil, Changed: change.Changed}
	case changes.KindSearch:
		return SearchMsg{Key: change.Key, On: change.On}
	case changes.KindWatch:
		return ask.WatchMsg{Status: change.Watch}
	case changes.KindScrobble:
		return ScrobbleMsg(change.Scrobble)
	default:
		return nil
	}
}
