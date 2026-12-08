// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package changes

import (
	"context"
	"testing"
	"testing/synctest"

	"github.com/stretchr/testify/assert"

	"github.com/nicholas-fedor/gofi/internal/scrobble"
	"github.com/nicholas-fedor/gofi/internal/source"
)

// drain takes every change a subscription has ready once its goroutine settles, in a synctest
// bubble.
//
// Parameters:
//   - t: the test.
//   - changes: the subscription.
//
// Returns:
//   - []Change: the changes, in order.
func drain(t *testing.T, changes <-chan Change) []Change {
	t.Helper()

	var taken []Change

	for {
		synctest.Wait()

		select {
		case c := <-changes:
			taken = append(taken, c)
		default:
			return taken
		}
	}
}

// TestBusPublish covers the change each call publishes, in order, to a subscriber that keeps
// up:
//   - the stations, gofi's own playlists, the favorites and the plays a command changed.
//   - how far a scan came and that it changed the index.
//   - a source a command put in search.
//   - how the folders are watched.
func TestBusPublish(t *testing.T) {
	t.Parallel()

	synctest.Test(t, func(t *testing.T) {
		status := source.WatchStatus{Folders: nil, PollEvery: 0, Watching: true}
		bus := NewBus()
		changes := bus.Subscribe(t.Context())
		sent := make([]Change, 0, 8)

		for _, publish := range []func(){
			bus.StationsChanged, bus.PlaylistsChanged, bus.FavoritesChanged, bus.HistoryChanged,
			func() { bus.ScanProgress(40, true) }, func() { bus.Scanned(true) },
			func() { bus.SearchChanged("local", false) }, func() { bus.WatchStatus(status) },
		} {
			publish()

			sent = append(sent, drain(t, changes)...)
		}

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
	})
}

// TestBusFallsBehind covers a subscriber that takes nothing for a long while, such as gofi serve
// playing for days with no terminal attached to the TUI it keeps. Its subscription has one
// change of each kind pending, even after a thousand of a kind. A scan that changed nothing
// keeps an earlier scan's change. Each source's search keeps its latest, and so does each
// server's new copy.
func TestBusFallsBehind(t *testing.T) {
	t.Parallel()

	synctest.Test(t, func(t *testing.T) {
		bus := NewBus()
		changes := bus.Subscribe(t.Context())

		// The subscriber's goroutine waits to hand over the stations change meanwhile.
		bus.StationsChanged()
		synctest.Wait()

		for range 1000 {
			bus.HistoryChanged()
			bus.FavoritesChanged()
		}

		bus.ScanProgress(10, true)
		bus.Scanned(true)
		bus.Scanned(false)
		bus.ScanProgress(90, true)
		bus.SearchChanged("subsonic:1", true)
		bus.SearchChanged("subsonic:2", true)
		bus.SearchChanged("subsonic:1", false)
		bus.Mirrored("subsonic:1")
		bus.Mirrored("subsonic:2")
		bus.Mirrored("subsonic:1")

		progress := change(KindProgress)
		progress.Percent, progress.Running = 90, true

		scanned := change(KindScanned)
		scanned.Changed = true

		first := change(KindSearch)
		first.Key = "subsonic:1"

		second := change(KindSearch)
		second.Key, second.On = "subsonic:2", true

		copied, copiedToo := change(KindMirrored), change(KindMirrored)
		copied.Key, copiedToo.Key = "subsonic:1", "subsonic:2"

		assert.Equal(t, []Change{
			change(KindStations), change(KindHistory), change(KindFavorites), progress, scanned, first, second, copied,
			copiedToo,
		}, drain(t, changes))
	})
}

// TestBusHeld covers what a new subscription starts with. That is how far a running scan has
// come, how the folders are watched and how scrobbling stands, as the folder watcher's first
// report reaches a TUI that starts after it. A change of another kind published before the
// subscription is not handed over.
func TestBusHeld(t *testing.T) {
	t.Parallel()

	synctest.Test(t, func(t *testing.T) {
		status := source.WatchStatus{Folders: nil, PollEvery: 0, Watching: true}
		bus := NewBus()

		report := scrobble.Report{Stream: "", Services: nil, Entry: 7}

		bus.StationsChanged()
		bus.ScanProgress(10, true)
		bus.WatchStatus(status)
		bus.ScrobbleReport(scrobble.Report{Stream: "", Services: nil, Entry: 6})
		bus.ScanProgress(30, true)
		bus.ScrobbleReport(report)

		progress := change(KindProgress)
		progress.Percent, progress.Running = 30, true

		watched := change(KindWatch)
		watched.Watch = status

		reported := change(KindScrobble)
		reported.Scrobble = report

		assert.Equal(t, []Change{progress, watched, reported}, drain(t, bus.Subscribe(t.Context())))
		assert.Equal(t, []Change{progress, watched, reported}, drain(t, bus.Subscribe(t.Context())),
			"each new subscription starts with what is so now")
	})
}

// TestPublishNeverWaits covers a publish with no subscriber, as the folder watcher's first report
// before any TUI runs is. It also covers one while a subscriber takes nothing. Each returns at
// once.
func TestPublishNeverWaits(t *testing.T) {
	t.Parallel()

	synctest.Test(t, func(t *testing.T) {
		bus := NewBus()
		published := make(chan struct{})

		go func() {
			defer close(published)

			bus.WatchStatus(source.WatchStatus{Folders: nil, PollEvery: 0, Watching: true})

			_ = bus.Subscribe(t.Context())

			for range 10 {
				bus.HistoryChanged()
			}
		}()

		synctest.Wait()

		select {
		case <-published:
		default:
			t.Fatal("publishing a change waited for a subscriber")
		}
	})
}

// TestSubscribeEnds covers a subscription whose context ends. Its channel closes and the bus
// drops it. A later publish is then delivered to no subscription.
func TestSubscribeEnds(t *testing.T) {
	t.Parallel()

	synctest.Test(t, func(t *testing.T) {
		bus := NewBus()
		ctx, cancel := context.WithCancel(t.Context())
		changes := bus.Subscribe(ctx)

		cancel()
		synctest.Wait()

		_, open := <-changes
		assert.False(t, open)

		bus.HistoryChanged()
		assert.Empty(t, bus.subs)
	})
}
