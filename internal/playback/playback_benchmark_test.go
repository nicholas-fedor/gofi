// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package playback

import (
	"fmt"
	"math/rand/v2"
	"testing"
	"time"

	"github.com/nicholas-fedor/gofi/internal/audio"
	"github.com/nicholas-fedor/gofi/internal/audio/audiotest"
	"github.com/nicholas-fedor/gofi/internal/playback/open"
	"github.com/nicholas-fedor/gofi/internal/playback/queue"
)

// benchQueues are the queue lengths the benchmarks use, for an album, a long playlist, and a whole
// library queued.
var benchQueues = []int{10, 1_000, 20_000}

// BenchmarkSnapshot measures the snapshot the controller publishes on every position tick while a
// track plays, four times a second with only the position changed.
func BenchmarkSnapshot(b *testing.B) {
	for _, n := range benchQueues {
		b.Run(fmt.Sprintf("queue=%d", n), func(b *testing.B) {
			c := benchController(n)

			b.ReportAllocs()

			for b.Loop() {
				c.state.Position += 250 * time.Millisecond

				_ = c.snapshot()
			}
		})
	}
}

// benchItems returns n local tracks, ten to an album, with tags of a typical length.
//
// Parameters:
//   - n: how many tracks to return.
//
// Returns:
//   - []queue.Item: the tracks.
func benchItems(n int) []queue.Item {
	out := make([]queue.Item, 0, n)

	for i := range n {
		album := fmt.Sprintf("Album Title Number %d", i/10)

		out = append(out, queue.Item{
			Source:   "local",
			Ref:      fmt.Sprintf("/home/user/Music/Artist Name %d/%s/%02d Track.flac", i/100, album, i%10+1),
			Title:    fmt.Sprintf("A Fairly Typical Track Title %d", i),
			Artist:   fmt.Sprintf("Artist Name %d", i/100),
			Album:    album,
			AlbumRef: album,
			Year:     1990 + i%30,
			Disc:     1,
			Number:   i%10 + 1,
			Duration: 4 * time.Minute,
			Format:   audio.Format{Codec: "FLAC", BitDepth: 16, SampleRate: 44_100, Bitrate: 0},
		})
	}

	return out
}

// benchController returns a controller that is not running, with n tracks queued and the middle one
// current, for benchmarks of what it does on its own goroutine.
//
// Parameters:
//   - n: how many tracks to queue.
//
// Returns:
//   - *Controller: the controller.
func benchController(n int) *Controller {
	c := &Controller{
		queue:   queue.New(rand.New(rand.NewPCG(1, 2))),
		sink:    audiotest.NewSink(nil, testRate, testAhead),
		streams: open.NewStreams(),
		state:   startState(),
	}

	ids := c.queue.Add(benchItems(n))
	c.state.Current = ids[n/2]
	c.state.Status = StatusPlaying

	return c
}
