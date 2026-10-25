// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package changes

import (
	"testing"
	"testing/synctest"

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
	hub.Replay()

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

// TestReplay covers the changes told before the TUI runs: kept rather than lost, the latest of
// each kind and of each source's search, a scan that changed the index staying changed, handed
// over in order by Replay ahead of a change told meanwhile, and later changes going straight to
// the TUI.
func TestReplay(t *testing.T) {
	t.Parallel()

	hub := NewHub()

	hub.StationsChanged()
	hub.ScanProgress(10, true)
	hub.Scanned(true)
	hub.SearchChanged("local", false)
	hub.SearchChanged("jellyfin:1", true)
	hub.ScanProgress(90, true)
	hub.Scanned(false)
	hub.SearchChanged("local", true)

	var sent []Change

	hub.Attach(func(c Change) {
		sent = append(sent, c)
		if len(sent) == 1 {
			hub.HistoryChanged()
		}
	})
	assert.Empty(t, sent, "nothing goes out before the replay")

	hub.Replay()
	hub.FavoritesChanged()
	hub.Replay()

	progress := change(KindProgress)
	progress.Percent, progress.Running = 90, true

	scanned := change(KindScanned)
	scanned.Changed = true

	local := change(KindSearch)
	local.Key, local.On = "local", true

	server := change(KindSearch)
	server.Key, server.On = "jellyfin:1", true

	assert.Equal(t, []Change{
		change(KindStations), progress, scanned, local, server, change(KindHistory), change(KindFavorites),
	}, sent)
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

// TestTellNeverWaits covers a change told before any TUI attaches, as the folder watcher's first
// report is: the call returns at once, so a TUI that never starts leaves no producer waiting.
func TestTellNeverWaits(t *testing.T) {
	t.Parallel()

	synctest.Test(t, func(t *testing.T) {
		hub := NewHub()
		told := make(chan struct{})

		go func() {
			defer close(told)

			hub.WatchStatus(watch.Status{Folders: nil, PollEvery: 0, Watching: true})
		}()

		synctest.Wait()

		select {
		case <-told:
		default:
			t.Fatal("telling a change waited for a TUI to attach")
		}
	})
}
