// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package remote

import (
	"fmt"
	"testing"
	"time"

	"github.com/nicholas-fedor/gofi/internal/playback"
	"github.com/nicholas-fedor/gofi/internal/playback/queue"
)

// benchQueues are the queue lengths the benchmarks use, for an album, a long playlist, and a whole
// library queued.
var benchQueues = []int{10, 1_000, 20_000}

// benchState returns a playing state with n local tracks queued and the middle one current.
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
			Source:   "local",
			Title:    fmt.Sprintf("A Fairly Typical Track Title %d", i),
			Artist:   fmt.Sprintf("Artist Name %d", i/100),
			Album:    fmt.Sprintf("Album %d", i/10),
			Duration: 4 * time.Minute,
		}})
	}

	return playback.State{
		Queue: queued, QueueVersion: 1, Current: uint64(n/2 + 1), Position: time.Second, Volume: 1,
		Status: playback.StatusPlaying,
	}
}

// BenchmarkStreamState measures what a state stream does with each state the controller publishes
// while a track plays, four times a second with only the position changed. The stream delays such a
// change.
func BenchmarkStreamState(b *testing.B) {
	for _, n := range benchQueues {
		b.Run(fmt.Sprintf("queue=%d", n), func(b *testing.B) {
			var filter stateFilter

			st := benchState(n)
			now := time.Now()

			filter.next(&st, now)

			b.ReportAllocs()

			for b.Loop() {
				st.Position += 250 * time.Millisecond

				_, _ = filter.next(&st, now)
			}
		})
	}
}
