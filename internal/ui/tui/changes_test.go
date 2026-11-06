// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package tui

import (
	"context"
	"testing"
	"testing/synctest"

	tea "charm.land/bubbletea/v2"
	"github.com/stretchr/testify/assert"

	"github.com/nicholas-fedor/gofi/internal/changes"
	"github.com/nicholas-fedor/gofi/internal/scrobble"
	"github.com/nicholas-fedor/gofi/internal/source"
	tuiview "github.com/nicholas-fedor/gofi/internal/ui/tui/view"
	sourcesview "github.com/nicholas-fedor/gofi/internal/ui/tui/view/sources"
)

// TestForwardChanges covers the message each change the bus delivers hands the program:
//   - the stations, gofi's own playlists, the favorites and the plays a command changed.
//   - how far a scan came, and that it changed the index.
//   - a source a command put in search.
//   - how the folders are watched.
//   - how scrobbling stands.
//
// A change of no kind the TUI knows hands nothing. The forwarding ends with its context or the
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
			func() { bus.ScrobbleReport(report) }, func() { bus.Publish(changes.Change{}) },
		} {
			publish()
			synctest.Wait()
		}

		cancel()
		<-done

		assert.Equal(t, []tea.Msg{
			tuiview.ChangedMsg{Kind: changes.KindStations},
			tuiview.ChangedMsg{Kind: changes.KindPlaylists},
			tuiview.ChangedMsg{Kind: changes.KindFavorites},
			tuiview.ChangedMsg{Kind: changes.KindHistory},
			scanProgressMsg{percent: 40, running: true},
			libraryScannedMsg{err: nil, changed: true},
			sourcesview.SearchMsg{Err: nil, Key: source.LocalKey, On: false},
			libraryWatchMsg{status: status},
			scrobbleStatusMsg(report),
		}, sent)

		forwardChanges(t.Context(), nil, func(tea.Msg) { t.Error("no subscription sends nothing") })
	})
}
