// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package live

import (
	tea "charm.land/bubbletea/v2"

	"github.com/nicholas-fedor/gofi/internal/changes"
	"github.com/nicholas-fedor/gofi/internal/source"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/view"
)

// ListedMsg carries what the source registry lists after a change, such as a source gofi source
// added, edited or removed through the running gofi.
type ListedMsg struct {
	// Listing is what the registry lists.
	Listing source.Listing
}

// ScanProgressMsg tells how far a whole scan of the music folders has come, which the Local card
// shows in place of its status while the scan runs.
type ScanProgressMsg struct {
	// Percent is how far the scan has come, from 0 to 100.
	Percent int
	// Running reports whether the scan runs. The last message of a scan says it ended.
	Running bool
}

// ScannedMsg reports that a scan of the music folders ended, whether the running gofi or the
// first run started it.
type ScannedMsg struct {
	// Err is the failure, or nil.
	Err error
	// Changed reports whether the scan added, changed or removed a track, which the local files'
	// listings and count then show.
	Changed bool
}

// WatchMsg tells how the running gofi keeps the music folders current, which the Local card's
// details show.
type WatchMsg struct {
	// Status is how the folders are kept current.
	Status source.WatchStatus
}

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
		return view.ChangedMsg{Kind: change.Kind}
	case changes.KindProgress:
		return ScanProgressMsg{Percent: change.Percent, Running: change.Running}
	case changes.KindScanned:
		return ScannedMsg{Err: nil, Changed: change.Changed}
	case changes.KindSearch:
		return SearchMsg{Key: change.Key, On: change.On}
	case changes.KindWatch:
		return WatchMsg{Status: change.Watch}
	case changes.KindScrobble:
		return ScrobbleMsg(change.Scrobble)
	default:
		return nil
	}
}
