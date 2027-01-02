// Copyright (c) Nicholas Fedor 2027 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package live

import (
	"context"
	"sync"
	"testing"
	"testing/synctest"
	"time"

	tea "charm.land/bubbletea/v2"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/internal/audio/audiotest"
	"github.com/nicholas-fedor/gofi/internal/changes"
	"github.com/nicholas-fedor/gofi/internal/playback"
	"github.com/nicholas-fedor/gofi/internal/playback/open"
	"github.com/nicholas-fedor/gofi/internal/scrobble"
	"github.com/nicholas-fedor/gofi/internal/source"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/ask"
)

// forwardRate is the sample rate of the controller the bridge test runs.
const forwardRate = 48000

// runController starts a playback controller over a fake sink with no sources. It returns the
// controller with the call that stops it, which the test's end also makes.
//
// Parameters:
//   - t: the test.
//
// Returns:
//   - *playback.Controller: the running controller.
//   - func(): stops the controller and waits for it.
func runController(t *testing.T) (*playback.Controller, func()) {
	t.Helper()

	eng, sink := audiotest.OpenEngine(t, forwardRate, 0)
	ctrl := playback.New(sink, eng, open.New(source.NewRegistry(), nil, nil), playback.Options{Rand: nil, Tick: time.Hour})

	ctx, cancel := context.WithCancel(t.Context())

	var wg sync.WaitGroup

	wg.Go(func() { assert.NoError(t, ctrl.Run(ctx)) })

	stop := sync.OnceFunc(func() {
		cancel()
		wg.Wait()
	})
	t.Cleanup(stop)

	return ctrl, stop
}

// TestForwardListings covers the program receiving each listing of the registry as an
// [ask.ListedMsg], until the registry closes the channel or the context ends. A model without a
// registry forwards nothing.
func TestForwardListings(t *testing.T) {
	t.Parallel()

	listings := make(chan source.Listing, 1)
	sent := make(chan tea.Msg, 1)
	done := make(chan struct{})

	go func() {
		defer close(done)

		forwardListings(t.Context(), listings, func(msg tea.Msg) { sent <- msg })
	}()

	listing := source.Listing{Builds: map[string]uint64{"s0": 1}, Sources: nil}
	listings <- listing

	assert.Equal(t, tea.Msg(ask.ListedMsg{Listing: listing}), <-sent)

	close(listings)
	<-done

	ctx, cancel := context.WithCancel(t.Context())
	cancel()

	forwardListings(ctx, make(chan source.Listing), func(tea.Msg) { t.Error("an ended forwarding sends nothing") })
	forwardListings(t.Context(), nil, func(tea.Msg) { t.Error("no registry sends nothing") })
}

// TestBridge covers the program receiving the playback state as a StateMsg, and the forwarding
// ending with its context. A controller that has stopped forwards nothing, and so does a TUI that
// hears no snapshots.
func TestBridge(t *testing.T) {
	t.Parallel()

	ctrl, stop := runController(t)
	ctx, cancel := context.WithCancel(t.Context())
	got := make(chan tea.Msg, 1)

	var wg sync.WaitGroup

	wg.Go(func() {
		bridge(ctx, ctrl, func(msg tea.Msg) {
			select {
			case got <- msg:
			case <-ctx.Done():
			}
		})
	})

	select {
	case msg := <-got:
		assert.IsType(t, StateMsg{}, msg)
	case <-time.After(5 * time.Second):
		require.Fail(t, "no state reached the program")
	}

	cancel()
	wg.Wait()

	stop()
	bridge(t.Context(), ctrl, func(tea.Msg) { assert.Fail(t, "a stopped controller sends no state") })
	bridge(t.Context(), nil, func(tea.Msg) { assert.Fail(t, "no snapshots send no state") })
}

// TestForwardChanges covers the message each change the bus delivers hands the program:
//   - the stations, gofi's own playlists, the favorites, and the plays a command changed.
//   - how far a scan came, and that it changed the index.
//   - a source a command put in search.
//   - how the folders are watched.
//   - how scrobbling stands.
//   - a new copy of a music server's listings.
//
// A change of no kind the TUI knows hands nothing on. The forwarding ends with its context or the
// subscription, or at once without a subscription.
func TestForwardChanges(t *testing.T) {
	t.Parallel()

	synctest.Test(t, func(t *testing.T) {
		status := source.WatchStatus{Folders: nil, PollEvery: 0, Watching: true}
		report := scrobble.Report{Stream: "", Services: nil, Entry: 7}
		bus := changes.NewBus()
		ctx, cancel := context.WithCancel(t.Context())
		events := bus.Subscribe(ctx)

		var sent []tea.Msg

		done := make(chan struct{})

		go func() {
			defer close(done)

			forwardChanges(ctx, events, func(msg tea.Msg) { sent = append(sent, msg) })
		}()

		for _, publish := range []func(){
			bus.StationsChanged, bus.PlaylistsChanged, bus.FavoritesChanged, bus.HistoryChanged,
			func() { bus.ScanProgress(40, true) }, func() { bus.Scanned(true) },
			func() { bus.SearchChanged(source.LocalKey, false) }, func() { bus.WatchStatus(status) },
			func() { bus.ScrobbleReport(report) }, func() { bus.Mirrored("subsonic:3") },
			bus.ArticlesChanged,
		} {
			publish()
			synctest.Wait()
		}

		cancel()
		<-done

		assert.Equal(t, []tea.Msg{
			ask.ChangedMsg{Kind: changes.KindStations},
			ask.ChangedMsg{Kind: changes.KindPlaylists},
			ask.ChangedMsg{Kind: changes.KindFavorites},
			ask.ChangedMsg{Kind: changes.KindHistory},
			ask.ScanProgressMsg{Percent: 40, Running: true},
			ask.ScannedMsg{Err: nil, Changed: true},
			SearchMsg{Key: source.LocalKey, On: false},
			ask.WatchMsg{Status: status},
			ScrobbleMsg(report),
			ListingsMsg{Key: "subsonic:3"},
			ListingsMsg{Key: ""},
		}, sent)

		forwardChanges(t.Context(), nil, func(tea.Msg) { t.Error("no subscription sends nothing") })

		unknown := make(chan changes.Change, 1)
		unknown <- changes.Change{}
		close(unknown)

		forwardChanges(t.Context(), unknown, func(tea.Msg) { t.Error("a change of no kind sends nothing") })
	})
}

// TestForwardNotices covers a notification sent while a program runs, which the program gets. One
// sent before the program started or after it ended reaches nobody.
func TestForwardNotices(t *testing.T) {
	t.Parallel()

	synctest.Test(t, func(t *testing.T) {
		notices := changes.NewNotices()
		notices.Send("Track 1 · Artist", "")

		ctx, cancel := context.WithCancel(t.Context())
		done := make(chan struct{})

		var sent []tea.Msg

		go func() {
			defer close(done)

			forwardNotices(ctx, notices, func(msg tea.Msg) { sent = append(sent, msg) })
		}()

		synctest.Wait()
		notices.Send("Track 2 · Artist", "Album · 2001")
		synctest.Wait()

		cancel()
		<-done
		synctest.Wait()
		notices.Send("Track 3 · Artist", "")

		assert.Equal(t, []tea.Msg{NoticeMsg{Title: "Track 2 · Artist", Body: "Album · 2001"}}, sent)

		forwardNotices(t.Context(), nil, func(tea.Msg) { t.Error("no notices send nothing") })
	})
}
