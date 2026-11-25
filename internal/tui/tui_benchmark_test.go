// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package tui

import (
	"fmt"
	"testing"
	"time"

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
			m, _ := tabsModel(b, 120, 36, listingBrowser(source.LocalKey, 5_000, 5_000))
			m.opts.Mouse = true
			m.mouse = m.newMouse()

			st := benchState(n)

			m.Update(live.StateMsg(st))
			m.View()

			b.ReportAllocs()

			for b.Loop() {
				st.Position += 250 * time.Millisecond

				m.Update(live.StateMsg(st))
				m.View()
			}
		})
	}
}
