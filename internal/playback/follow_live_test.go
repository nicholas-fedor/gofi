// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package playback

import (
	"context"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/internal/audio"
	"github.com/nicholas-fedor/gofi/internal/audio/audiotest"
)

// grooveSalad is what a station's stream says about itself.
var grooveSalad = audio.Live{
	Name:        "SomaFM: Groove Salad",
	Genre:       "Ambient",
	Description: "Ambient beats & grooves",
	Format:      audio.Format{Codec: "MP3", BitDepth: 0, SampleRate: 0, Bitrate: 128},
	Variable:    false,
	ICY:         true,
}

// lossless is what a lossless station's stream says about itself.
var lossless = audio.Live{
	Name: "", Genre: "", Description: "", Format: audio.Format{Codec: "FLAC", BitDepth: 0, SampleRate: 0, Bitrate: 0},
	Variable: true, ICY: false,
}

// TestRecordLive covers a stream's details showing once its track loads, while its entry is
// current. Each stream shows its own details when it opens again after another stream.
func TestRecordLive(t *testing.T) {
	t.Parallel()

	feeds := map[string]*audio.LiveFeed{"station": {Info: grooveSalad}, "next": {Info: lossless}}
	h := liveHarness(t, feeds, "station", "next")
	ctx := t.Context()

	require.NoError(t, h.c.Play(ctx, items("station", "next"), 0))

	st := h.settle(t)
	assert.Equal(t, grooveSalad, st.Stream)

	require.NoError(t, h.c.Next(ctx))

	st = h.settle(t)
	assert.Equal(t, lossless, st.Stream)

	require.NoError(t, h.c.Prev(ctx))

	st = h.settle(t)
	assert.Equal(t, grooveSalad, st.Stream, "each stream keeps its own details")
}

// TestTakeTitles covers a live stream's title showing while its entry is current. A title of the
// next stream is kept until that stream plays, without hiding the current one's. Each title goes
// with its entry.
func TestTakeTitles(t *testing.T) {
	t.Parallel()

	station, next := new(audio.LiveFeed), new(audio.LiveFeed)
	h := liveHarness(t, map[string]*audio.LiveFeed{"station": station, "next": next}, "station", "next")
	ctx := t.Context()

	require.NoError(t, h.c.Play(ctx, items("station", "next"), 0))

	station.Set(audio.OnAir{Title: "Massive Attack - Teardrop", Art: "https://x.example/mezzanine.jpg"})

	st := h.titles(t)
	assert.Equal(t, "Massive Attack - Teardrop", st.StreamTitle)
	assert.Equal(t, "https://x.example/mezzanine.jpg", st.StreamArt, "the art goes with its title")

	key, ref := st.Cover()
	assert.Equal(t, "test", key, "the entry's source fetches the stream's art")
	assert.Equal(t, "https://x.example/mezzanine.jpg", ref)

	next.Set(audio.OnAir{Title: "Up next", Art: ""})

	st = h.titles(t)
	assert.Equal(t, "Massive Attack - Teardrop", st.StreamTitle, "the next stream's title waits for its entry")

	require.NoError(t, h.c.Next(ctx))

	st = h.titles(t)
	assert.Equal(t, "Up next", st.StreamTitle)
	assert.Empty(t, st.StreamArt, "a stream that names no art shows none")

	require.NoError(t, h.c.Prev(ctx))

	st = h.titles(t)
	assert.Equal(t, "Massive Attack - Teardrop", st.StreamTitle, "each stream keeps its own title")
}

// TestTickTakesTitles covers the controller's tick taking a title and publishing it to its
// subscribers.
func TestTickTakesTitles(t *testing.T) {
	t.Parallel()

	feed := new(audio.LiveFeed)
	opener := &fakeOpener{frames: uniform(testRate*4, "station"), feeds: map[string]*audio.LiveFeed{"station": feed}}
	eng, sink := audiotest.OpenEngine(t, testRate, testAhead)
	ctrl := New(sink, eng, opener, Options{Rand: nil, Tick: time.Millisecond})

	ctx, cancel := context.WithCancel(t.Context())
	done := make(chan struct{})

	go func() {
		assert.NoError(t, ctrl.Run(ctx))
		close(done)
	}()

	t.Cleanup(func() {
		cancel()
		<-done
	})

	states, err := ctrl.Subscribe(ctx)
	require.NoError(t, err)
	require.NoError(t, ctrl.Play(ctx, items("station"), 0))

	feed.Set(audio.OnAir{Title: "Boards of Canada - Roygbiv", Art: ""})

	deadline := time.After(eventually)

	for {
		select {
		case st := <-states:
			if st.StreamTitle == "Boards of Canada - Roygbiv" {
				return
			}
		case <-deadline:
			require.FailNow(t, "the tick never took the title")
		}
	}
}

// TestPauseReleasesLiveStream covers pausing a live stream, which ends its connection so that no
// audio goes stale, and resuming it, which connects again. Between the two, the entry is still
// current and paused, with what its stream said and what the listener heard. It holds for every
// way to pause and resume.
func TestPauseReleasesLiveStream(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name   string
		pause  func(*Controller, context.Context) error
		resume func(*Controller, context.Context) error
	}{
		{name: "pause and resume", pause: (*Controller).Pause, resume: (*Controller).Resume},
		{name: "toggle", pause: (*Controller).Toggle, resume: (*Controller).Toggle},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			h := stationHarness(t)
			ctx := t.Context()

			require.NoError(t, h.c.Play(ctx, items("station"), 0))

			heard := h.play(t, 100).Position
			require.Positive(t, heard)

			require.NoError(t, tt.pause(h.c, ctx))
			awaitClosed(t, h, 1)

			st := h.settle(t)
			assert.Equal(t, StatusPaused, st.Status)
			assert.False(t, st.Loading)
			assert.Equal(t, "station", current(&st))
			assert.Equal(t, grooveSalad, st.Stream)
			assert.Equal(t, heard, st.Position, "the position stays as it was heard")
			assert.False(t, h.sink.Playing())
			assert.Equal(t, 1, h.opener.tries("station"))

			require.NoError(t, tt.resume(h.c, ctx))

			st = h.settle(t)
			assert.Equal(t, StatusPlaying, st.Status)
			assert.True(t, st.Heard())
			assert.Equal(t, "station", current(&st))
			assert.Zero(t, st.Position, "the new connection starts over")
			assert.True(t, h.sink.Playing())
			assert.Equal(t, 2, h.opener.tries("station"), "resuming connects again")
		})
	}
}

// TestPauseKeepsTrack covers pausing a track, which keeps its decoder and its place, unlike a live
// stream.
func TestPauseKeepsTrack(t *testing.T) {
	t.Parallel()

	h := stationHarness(t)
	ctx := t.Context()

	require.NoError(t, h.c.Play(ctx, items("song"), 0))

	heard := h.play(t, 100).Position

	require.NoError(t, h.c.Pause(ctx))
	assert.Equal(t, heard, h.settle(t).Position)

	require.NoError(t, h.c.Resume(ctx))

	st := h.settle(t)
	assert.Equal(t, heard, st.Position)
	assert.Equal(t, 1, h.opener.tries("song"))

	_, closed := h.opener.counts()
	assert.Zero(t, closed)
}

// TestPauseWhileLiveStreamOpens covers pausing a live stream that still connects. The open is
// abandoned and what it opened closes. Resuming connects again.
func TestPauseWhileLiveStreamOpens(t *testing.T) {
	t.Parallel()

	h := stationHarness(t)
	ctx := t.Context()
	starts := holdOpens(h.opener, "station")

	require.NoError(t, h.c.Play(ctx, items("station"), 0))
	assert.Equal(t, "station", <-starts)
	require.NoError(t, h.c.Pause(ctx))

	st, err := h.c.State(ctx)
	require.NoError(t, err)
	assert.Equal(t, StatusPaused, st.Status)
	assert.False(t, st.Loading, "nothing opens while the stream is paused")

	release(h.opener, "station")
	awaitClosed(t, h, 1)

	require.NoError(t, h.c.Resume(ctx))

	st = h.settle(t)
	assert.True(t, st.Heard())
	assert.Equal(t, 2, h.opener.tries("station"))
}

// TestPausedLiveEntryWaits covers a live entry becoming current while paused, as it may when the
// entry before it leaves the queue or fails to open. It connects only on resume.
func TestPausedLiveEntryWaits(t *testing.T) {
	t.Parallel()

	t.Run("the entry before it is removed", func(t *testing.T) {
		t.Parallel()

		h := stationHarness(t)
		ctx := t.Context()

		require.NoError(t, h.c.Play(ctx, items("song", "station"), 0))

		st := h.settle(t)

		require.NoError(t, h.c.Pause(ctx))
		require.NoError(t, h.c.Remove(ctx, st.Queue[0].ID))

		st = h.settle(t)
		assert.Equal(t, StatusPaused, st.Status)
		assert.False(t, st.Loading)
		assert.Equal(t, "station", current(&st))
		assert.Zero(t, h.opener.tries("station"))

		require.NoError(t, h.c.Resume(ctx))
		assert.True(t, new(h.settle(t)).Heard())
		assert.Equal(t, 1, h.opener.tries("station"))
	})

	t.Run("the entry before it fails to open", func(t *testing.T) {
		t.Parallel()

		h := stationHarness(t)
		ctx := t.Context()

		holdOpens(h.opener, "gone")

		require.NoError(t, h.c.Play(ctx, items("gone", "station"), 0))
		require.NoError(t, h.c.Pause(ctx))
		release(h.opener, "gone")

		st := h.waitState(t, func(st *State) bool { return !st.Loading })
		assert.Equal(t, StatusPaused, st.Status)
		assert.Equal(t, "station", current(&st))
		require.ErrorIs(t, st.Err, errMissing)
		assert.Zero(t, h.opener.tries("station"))

		require.NoError(t, h.c.Resume(ctx))
		assert.True(t, new(h.settle(t)).Heard())
		assert.Equal(t, 1, h.opener.tries("station"))
	})
}

// TestSeekReleasedLiveStream covers seeking in a paused live stream, which has no connection. It
// is refused as a seek in a playing one is, not as though nothing were current.
func TestSeekReleasedLiveStream(t *testing.T) {
	t.Parallel()

	h := stationHarness(t)
	ctx := t.Context()

	require.NoError(t, h.c.Play(ctx, items("station"), 0))
	h.settle(t)
	require.NoError(t, h.c.Pause(ctx))

	require.ErrorIs(t, h.c.Seek(ctx, time.Second), audio.ErrNotSeekable)
	require.ErrorIs(t, h.c.Prev(ctx), audio.ErrNotSeekable)
}

// liveHarness starts a harness whose refs play for four seconds, the ones in feeds as live
// streams.
//
// Parameters:
//   - t: the test.
//   - feeds: the live streams' feeds by ref.
//   - refs: every ref the harness plays.
//
// Returns:
//   - *harness: the harness.
func liveHarness(t *testing.T, feeds map[string]*audio.LiveFeed, refs ...string) *harness {
	t.Helper()

	opener := &fakeOpener{frames: uniform(testRate*4, refs...), feeds: feeds}

	return newHarnessFor(t, opener, opener)
}

// stationHarness starts a harness where station plays as a live stream and song as a track of one
// second.
//
// Parameters:
//   - t: the test.
//
// Returns:
//   - *harness: the harness.
func stationHarness(t *testing.T) *harness {
	t.Helper()

	opener := &fakeOpener{
		frames: map[string]int{"station": testRate * 4, "song": testRate},
		feeds:  map[string]*audio.LiveFeed{"station": {Info: grooveSalad}},
	}

	return newHarnessFor(t, opener, opener)
}

// awaitClosed waits until count of the tracks the harness opened have closed, since a track
// closes off the controller's goroutine.
//
// Parameters:
//   - t: the test.
//   - h: the harness.
//   - count: how many tracks must have closed.
func awaitClosed(t *testing.T, h *harness, count int) {
	t.Helper()

	require.Eventually(t, func() bool {
		_, closed := h.opener.counts()

		return closed == count
	}, eventually, time.Millisecond)
}
