// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package tui

import (
	"testing"

	tea "charm.land/bubbletea/v2"
	"github.com/stretchr/testify/assert"

	"github.com/nicholas-fedor/gofi/internal/changes"
	"github.com/nicholas-fedor/gofi/internal/sources"
	"github.com/nicholas-fedor/gofi/internal/sources/local/watch"
	sourcesview "github.com/nicholas-fedor/gofi/internal/ui/tui/view/sources"
)

// TestSendChanges covers the message each change a hub tells of hands the program: the
// stations, gofi's own playlists, the favorites and the plays a command changed, how far a scan
// came and that it changed the index, a source a command put in search, and how the folders are
// watched. A change of no kind the TUI knows hands nothing.
func TestSendChanges(t *testing.T) {
	t.Parallel()

	status := watch.Status{Folders: nil, PollEvery: 0, Watching: true}
	hub := changes.NewDetachedHub()

	var sent []tea.Msg

	hub.Attach(sendChanges(func(msg tea.Msg) { sent = append(sent, msg) }))

	hub.StationsChanged()
	hub.PlaylistsChanged()
	hub.FavoritesChanged()
	hub.HistoryChanged()
	hub.ScanProgress(40, true)
	hub.Scanned(true)
	hub.SearchChanged(sources.LocalKey, false)
	hub.WatchStatus(status)

	assert.Equal(t, []tea.Msg{
		stationsChangedMsg{},
		playlistsChangedMsg{},
		favoritesChangedMsg{},
		historyChangedMsg{},
		scanProgressMsg{percent: 40, running: true},
		libraryScannedMsg{err: nil, changed: true},
		sourcesview.SearchMsg{Err: nil, Key: sources.LocalKey, On: false},
		libraryWatchMsg{status: status},
	}, sent)

	assert.Nil(t, messageOf(changes.Change{}), "a change of no kind hands nothing")
}
