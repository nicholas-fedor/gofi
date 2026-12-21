// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package resume

import (
	"fmt"
	"path/filepath"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/internal/playback"
	"github.com/nicholas-fedor/gofi/internal/playback/queue"
	"github.com/nicholas-fedor/gofi/internal/store"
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
			Ref:      fmt.Sprintf("/home/user/Music/Artist Name %d/Album %d/%02d Track.flac", i/100, i/10, i%10+1),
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

// benchStore opens a store in a temporary directory and closes it when the benchmark ends.
//
// Parameters:
//   - b: the benchmark.
//
// Returns:
//   - *store.Store: the store.
func benchStore(b *testing.B) *store.Store {
	b.Helper()

	db, err := store.Open(b.Context(), filepath.Join(b.TempDir(), "gofi.db"), store.Options{})
	require.NoError(b, err)
	b.Cleanup(func() { _ = db.Close() })

	return db
}

// BenchmarkSave measures saving the whole resume state, which a change to the queue needs.
func BenchmarkSave(b *testing.B) {
	for _, n := range benchQueues {
		b.Run(fmt.Sprintf("queue=%d", n), func(b *testing.B) {
			db := benchStore(b)
			state := benchState(n)
			saved := state.Saved()

			b.ReportAllocs()

			for b.Loop() {
				require.NoError(b, saveQueue(b.Context(), db, &saved))
			}
		})
	}
}

// BenchmarkSavePosition measures the save the saver makes every five seconds while a track plays,
// when only the position changed.
func BenchmarkSavePosition(b *testing.B) {
	for _, n := range benchQueues {
		b.Run(fmt.Sprintf("queue=%d", n), func(b *testing.B) {
			follower := saver{db: benchStore(b)}
			state := benchState(n)

			require.NoError(b, follower.save(b.Context(), &state))
			follower.last = state

			b.ReportAllocs()

			for b.Loop() {
				state.Position += 5 * time.Second

				require.NoError(b, follower.save(b.Context(), &state))
			}
		})
	}
}

// BenchmarkSaveTrackChange measures the save the saver makes when the next track starts, which
// changes the current entry and leaves the queue as it is.
func BenchmarkSaveTrackChange(b *testing.B) {
	for _, n := range benchQueues {
		b.Run(fmt.Sprintf("queue=%d", n), func(b *testing.B) {
			follower := saver{db: benchStore(b)}
			state := benchState(n)

			require.NoError(b, follower.save(b.Context(), &state))
			follower.last = state

			b.ReportAllocs()

			for b.Loop() {
				state.Current = state.Current%uint64(n) + 1

				require.NoError(b, follower.save(b.Context(), &state))
			}
		})
	}
}

// BenchmarkChanged measures telling whether a state differs from the last in more than its
// position, which the saver does for every state the controller publishes, four times a second
// while a track plays.
func BenchmarkChanged(b *testing.B) {
	for _, n := range benchQueues {
		b.Run(fmt.Sprintf("queue=%d", n), func(b *testing.B) {
			last := benchState(n)
			next := benchState(n)
			next.Position = time.Minute

			b.ReportAllocs()

			for b.Loop() {
				_ = changed(&last, &next)
			}
		})
	}
}
