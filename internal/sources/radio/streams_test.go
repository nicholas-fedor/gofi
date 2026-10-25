// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package radio

import (
	"context"
	"strconv"
	"testing"
	"testing/synctest"

	"github.com/stretchr/testify/assert"

	"github.com/nicholas-fedor/gofi/internal/media"
	"github.com/nicholas-fedor/gofi/internal/playback"
)

// mp3Stream returns a report of an MP3 stream at kbps.
//
// Parameters:
//   - kbps: the bitrate.
//
// Returns:
//   - playback.Stream: the report.
func mp3Stream(kbps int) playback.Stream {
	return playback.Stream{
		Name: "", Genre: "", Description: "", Variable: false, ICY: true,
		Format: media.Format{Codec: "MP3", BitDepth: 0, SampleRate: 0, Bitrate: kbps},
	}
}

// TestStreamsKeepEachStation covers reports of two stations both reaching Next in the order
// they came, as when the next entry's stream opens right after the current one's, and a
// station's newer report replacing its older one in place.
func TestStreamsKeepEachStation(t *testing.T) {
	t.Parallel()

	streams := NewStreams()
	streams.Set("current", mp3Stream(128))
	streams.Set("next", mp3Stream(192))
	streams.Set("current", mp3Stream(256))

	ref, stream, ok := streams.Next(t.Context())
	assert.True(t, ok)
	assert.Equal(t, "current", ref)
	assert.Equal(t, mp3Stream(256), stream)

	ref, stream, ok = streams.Next(t.Context())
	assert.True(t, ok)
	assert.Equal(t, "next", ref)
	assert.Equal(t, mp3Stream(192), stream)

	ctx, cancel := context.WithCancel(t.Context())
	cancel()

	_, _, ok = streams.Next(ctx)
	assert.False(t, ok, "with nothing pending, Next ends with its context")
}

// TestStreamsSetNeverBlocks covers Set returning at once however many reports wait unread, so
// opening a stream never waits on the reader of the reports. In the bubble, a Set blocked on
// the wake-up would leave its goroutine durably blocked when Wait returns.
func TestStreamsSetNeverBlocks(t *testing.T) {
	t.Parallel()

	synctest.Test(t, func(t *testing.T) {
		streams := NewStreams()
		done := make(chan struct{})

		go func() {
			defer close(done)

			for i := range 100 {
				streams.Set("station-"+strconv.Itoa(i%10), mp3Stream(i))
			}
		}()

		synctest.Wait()

		select {
		case <-done:
		default:
			t.Fatal("Set blocked with nobody reading")
		}

		for i := range 10 {
			ref, stream, ok := streams.Next(t.Context())
			assert.True(t, ok)
			assert.Equal(t, "station-"+strconv.Itoa(i), ref, "one report per station, oldest first")
			assert.Equal(t, mp3Stream(90+i), stream, "the station's latest report")
		}
	})
}

// TestStreamsWaitForSet covers Next waiting until a report arrives from another goroutine.
func TestStreamsWaitForSet(t *testing.T) {
	t.Parallel()

	synctest.Test(t, func(t *testing.T) {
		streams := NewStreams()
		got := make(chan string, 1)

		go func() {
			ref, _, _ := streams.Next(t.Context())
			got <- ref
		}()

		synctest.Wait()
		assert.Empty(t, got, "Next waits while nothing is pending")

		streams.Set("station", mp3Stream(128))
		synctest.Wait()
		assert.Equal(t, "station", <-got)
	})
}

// TestStreamsSpareWakeUp covers Next waiting again after a wake-up whose report another call
// already read, rather than returning an empty report.
func TestStreamsSpareWakeUp(t *testing.T) {
	t.Parallel()

	synctest.Test(t, func(t *testing.T) {
		streams := NewStreams()
		streams.wake()

		got := make(chan string, 1)

		go func() {
			ref, _, _ := streams.Next(t.Context())
			got <- ref
		}()

		synctest.Wait()
		assert.Empty(t, got, "the spare wake-up finds nothing and Next waits again")

		streams.Set("late", mp3Stream(64))
		synctest.Wait()
		assert.Equal(t, "late", <-got)
	})
}
