// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package rig

import (
	"fmt"
	"testing"
	"time"

	tea "charm.land/bubbletea/v2"

	"github.com/nicholas-fedor/gofi/internal/playback"
	"github.com/nicholas-fedor/gofi/internal/playback/queue"
	"github.com/nicholas-fedor/gofi/internal/source"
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

// BenchmarkScrollbarDrag measures one step of a drag of the Albums list's scrollbar over 50,000
// albums: the update, the commands it starts, such as the pages the new window misses, and the
// frame it draws. The frame is 120 by 36 cells. The drag runs down and back up the 25-cell track,
// so every step shows another window.
func BenchmarkScrollbarDrag(b *testing.B) {
	const (
		col    = 118
		top    = 4
		bottom = 28
	)

	r := New(b, &Config{Sources: Over(ListingBrowser(source.LocalKey, 50_000, 50_000))})
	r.Size(120, 36)
	r.Run(r.Update(tea.MouseClickMsg{X: col, Y: top, Button: tea.MouseLeft, Mod: 0}))

	b.ReportAllocs()

	row, step := top, 1

	for b.Loop() {
		row += step
		if row == bottom || row == top {
			step = -step
		}

		r.Run(r.Update(tea.MouseMotionMsg{X: col, Y: row, Button: tea.MouseLeft, Mod: 0}))
		r.Screen().View()
	}
}
