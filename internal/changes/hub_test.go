// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package changes

import (
	"sync"
	"testing"

	"github.com/stretchr/testify/assert"

	"github.com/nicholas-fedor/gofi/internal/sources/local/watch"
)

// TestHub covers the change each call hands the attached TUI: the stations, gofi's own playlists,
// the favorites and the plays a command changed, how far a scan came and that it changed the
// index, a source a command put in search, and how the folders are watched.
func TestHub(t *testing.T) {
	t.Parallel()

	status := watch.Status{Folders: nil, PollEvery: 0, Watching: true}
	hub := NewHub()

	var sent []Change

	hub.Attach(func(c Change) { sent = append(sent, c) })

	hub.StationsChanged()
	hub.PlaylistsChanged()
	hub.FavoritesChanged()
	hub.HistoryChanged()
	hub.ScanProgress(40, true)
	hub.Scanned(true)
	hub.SearchChanged("local", false)
	hub.WatchStatus(status)

	progress := change(KindProgress)
	progress.Percent, progress.Running = 40, true

	scanned := change(KindScanned)
	scanned.Changed = true

	search := change(KindSearch)
	search.Key = "local"

	watched := change(KindWatch)
	watched.Watch = status

	assert.Equal(t, []Change{
		change(KindStations), change(KindPlaylists), change(KindFavorites), change(KindHistory),
		progress, scanned, search, watched,
	}, sent)
}

// TestHubWaits covers a change told before the TUI runs, which waits for the TUI to attach
// rather than being lost.
func TestHubWaits(t *testing.T) {
	t.Parallel()

	hub := NewHub()
	sent := make(chan Change, 1)

	var wg sync.WaitGroup

	wg.Go(hub.StationsChanged)

	hub.Attach(func(c Change) { sent <- c })
	wg.Wait()

	assert.Equal(t, change(KindStations), <-sent)
}

// TestDetachedHub covers the hub of gofi serve, which drops each change at once while no TUI is
// attached, hands the changes to the TUI attached, and drops them again once it is detached.
func TestDetachedHub(t *testing.T) {
	t.Parallel()

	hub := NewDetachedHub()

	hub.StationsChanged()
	hub.WatchStatus(watch.Status{Folders: nil, PollEvery: 0, Watching: false})

	var sent []Change

	hub.Attach(func(c Change) { sent = append(sent, c) })
	hub.ScanProgress(10, true)
	hub.Detach()
	hub.HistoryChanged()

	progress := change(KindProgress)
	progress.Percent, progress.Running = 10, true

	assert.Equal(t, []Change{progress}, sent)
}
