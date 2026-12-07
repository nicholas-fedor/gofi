// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package rig

import (
	"fmt"
	"os"
	"path/filepath"
	"testing"
	"time"

	tea "charm.land/bubbletea/v2"

	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/internal/library/favorites"
	"github.com/nicholas-fedor/gofi/internal/playback"
	"github.com/nicholas-fedor/gofi/internal/playback/queue"
	"github.com/nicholas-fedor/gofi/internal/playback/queue/queuetest"
	"github.com/nicholas-fedor/gofi/internal/source"
	"github.com/nicholas-fedor/gofi/internal/store"
	"github.com/nicholas-fedor/gofi/internal/tui/screen/live"
)

// benchState returns a playing state with n tracks queued and the middle one current.
//
// Parameters:
//   - n: how many tracks to queue.
//
// Returns:
//   - playback.State: the state.
func benchState(n int) playback.State {
	queued := make([]queue.Entry, 0, n)

	for i := range n {
		queued = append(queued, queue.Entry{ID: uint64(i + 1), Item: queue.Item{
			Source:   source.LocalKey,
			Ref:      fmt.Sprintf("/music/%d.flac", i),
			Title:    fmt.Sprintf("A Fairly Typical Track Title %d", i),
			Artist:   fmt.Sprintf("Artist Name %d", i/100),
			Album:    fmt.Sprintf("Album %d", i/10),
			Duration: 4 * time.Minute,
		}})
	}

	return playback.State{
		Queue: queued, QueueVersion: 1, Current: uint64(n/2 + 1), Position: time.Second,
		Duration: 4 * time.Minute, Volume: 1, Status: playback.StatusPlaying,
	}
}

// BenchmarkPlayingTick measures what the TUI does with each state the controller publishes while a
// track plays, four times a second. That is the update, then the frame it draws. The frame is 120
// by 36 cells with the mouse on, as ui.mouse defaults to.
func BenchmarkPlayingTick(b *testing.B) {
	for _, n := range []int{10, 5_000} {
		b.Run(fmt.Sprintf("queue=%d", n), func(b *testing.B) {
			r := New(b, &Config{Sources: Over(ListingBrowser(source.LocalKey, 5_000, 5_000))})
			r.Size(120, 36)

			st := benchState(n)

			r.Update(live.StateMsg(st))
			r.Screen().View()

			b.ReportAllocs()

			for b.Loop() {
				st.Position += 250 * time.Millisecond

				r.Update(live.StateMsg(st))
				r.Screen().View()
			}
		})
	}
}

// BenchmarkScrollbarJump measures one jump of the Albums list's scrollbar over 50,000 albums: a
// press on the track, which shows the window there, the pages that window misses, and the frame it
// draws. The frame is 120 by 36 cells. The presses run down and back up the 25-cell track, so
// every one shows another window.
func BenchmarkScrollbarJump(b *testing.B) {
	const (
		col    = 118
		top    = 4
		bottom = 28
	)

	r := New(b, &Config{Sources: Over(ListingBrowser(source.LocalKey, 50_000, 50_000))})
	r.Size(120, 36)

	b.ReportAllocs()

	row, step := top, 1

	for b.Loop() {
		row += step
		if row == bottom || row == top {
			step = -step
		}

		r.Run(r.Update(tea.MouseClickMsg{X: col, Y: row, Button: tea.MouseLeft, Mod: 0}))
		r.Run(r.Update(tea.MouseReleaseMsg{X: col, Y: row, Button: tea.MouseLeft, Mod: 0}))
		r.Screen().View()
	}
}

// BenchmarkPlayingTickLoaded measures the same tick with the favorites kept, after the Albums list
// has loaded 100 rows and after it has loaded 50,000 of its 100,000. A tick asks the favorites
// about the rows near the ones in view alone, so it costs the same however many rows have loaded.
func BenchmarkPlayingTickLoaded(b *testing.B) {
	for _, loaded := range []int{100, 50_000} {
		b.Run(fmt.Sprintf("loaded=%d", loaded), func(b *testing.B) {
			db, err := store.Open(b.Context(), filepath.Join(b.TempDir(), "gofi.db"), store.Options{Migrations: nil})
			require.NoError(b, err)

			defer func() { require.NoError(b, db.Close()) }()

			favs := favorites.NewLibrary(db, queuetest.Empty, favorites.NewStoreChecker(db, os.Stat))
			r := New(b, &Config{Sources: Over(ListingBrowser(source.LocalKey, 100_000, 100_000)), Favorites: favs})
			r.Size(120, 36)

			// A page down moves 25 rows, so 4 of them load another page of 100.
			for range loaded / 25 {
				r.Press("pgdown")
			}

			st := benchState(10)

			r.Update(live.StateMsg(st))
			r.Screen().View()

			b.ReportAllocs()

			for b.Loop() {
				st.Position += 250 * time.Millisecond

				r.Update(live.StateMsg(st))
				r.Screen().View()
			}
		})
	}
}
