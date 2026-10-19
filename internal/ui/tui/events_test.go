// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package tui

import (
	"sync"
	"testing"

	tea "charm.land/bubbletea/v2"
	"github.com/stretchr/testify/assert"

	"github.com/nicholas-fedor/gofi/internal/sources"
	"github.com/nicholas-fedor/gofi/internal/sources/local/watch"
	sourcesview "github.com/nicholas-fedor/gofi/internal/ui/tui/view/sources"
)

// TestEvents covers the message each change the events tell of hands the program: the stations,
// gofi's own playlists, the favorites and the plays a command changed, how far a scan came and
// that it changed the index, a source a command put in search, and how the folders are watched.
func TestEvents(t *testing.T) {
	t.Parallel()

	status := watch.Status{Folders: nil, PollEvery: 0, Watching: true}
	events := NewEvents()

	var sent []tea.Msg

	events.attach(func(msg tea.Msg) { sent = append(sent, msg) })

	events.StationsChanged()
	events.PlaylistsChanged()
	events.FavoritesChanged()
	events.HistoryChanged()
	events.ScanProgress(40, true)
	events.Scanned(true)
	events.SearchChanged(sources.LocalKey, false)
	events.WatchStatus(status)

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
}

// TestEventsWait covers a change told before the program runs, which waits for Run to attach
// the program rather than being lost.
func TestEventsWait(t *testing.T) {
	t.Parallel()

	events := NewEvents()
	sent := make(chan tea.Msg, 1)

	var wg sync.WaitGroup

	wg.Go(events.StationsChanged)

	events.attach(func(msg tea.Msg) { sent <- msg })
	wg.Wait()

	assert.Equal(t, stationsChangedMsg{}, <-sent)
}

// TestDetachedEvents covers the events of gofi serve, which drop each change at once while no
// program is attached, hand the changes to the program attached, and drop them again once it
// is detached.
func TestDetachedEvents(t *testing.T) {
	t.Parallel()

	events := NewDetachedEvents()
	status := watch.Status{Folders: nil, PollEvery: 0, Watching: false}

	events.StationsChanged()
	events.WatchStatus(status)

	var sent []tea.Msg

	events.attach(func(msg tea.Msg) { sent = append(sent, msg) })
	events.ScanProgress(10, true)
	events.detach()
	events.HistoryChanged()

	assert.Equal(t, []tea.Msg{scanProgressMsg{percent: 10, running: true}}, sent)
}
