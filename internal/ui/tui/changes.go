// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package tui

import (
	tea "charm.land/bubbletea/v2"

	"github.com/nicholas-fedor/gofi/internal/changes"
	tuiview "github.com/nicholas-fedor/gofi/internal/ui/tui/view"
	sourcesview "github.com/nicholas-fedor/gofi/internal/ui/tui/view/sources"
)

// messageOf returns the message a change made outside the TUI hands the program.
//
// Parameters:
//   - change: the change, as a [changes.Bus] delivers it.
//
// Returns:
//   - tea.Msg: the message, or nil for a change of no kind the TUI knows.
//
//nolint:ireturn // One case per change kind, each a message of its own type, as bubbletea takes them.
func messageOf(change changes.Change) tea.Msg {
	switch change.Kind {
	case changes.KindFavorites, changes.KindHistory, changes.KindPlaylists, changes.KindStations:
		return tuiview.ChangedMsg{Kind: change.Kind}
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

// libraryChanged follows a change to one of gofi's own libraries, made through the TUI or by a
// command. After a change to the favorites, the views mark their rows again. Every part hears of
// the change, so the views that list the library list it again.
//
// Parameters:
//   - kind: the library that changed.
//
// Returns:
//   - tea.Cmd: the commands that list it again, or nil.
func (m *Model) libraryChanged(kind changes.Kind) tea.Cmd {
	if kind == changes.KindFavorites {
		m.view.marks.Changed()
	}

	return m.view.partsAll(tuiview.ChangedMsg{Kind: kind})
}
