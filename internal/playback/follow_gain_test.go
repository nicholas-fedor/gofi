// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package playback

import (
	"context"
	"math"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/internal/audio"
	"github.com/nicholas-fedor/gofi/internal/audio/eq"
	"github.com/nicholas-fedor/gofi/internal/playback/queue"
	"github.com/nicholas-fedor/gofi/internal/playback/replaygain"
)

// TestReplayGainAuto covers auto mode across album boundaries as the queue plays.
//
// Album gain applies while two tracks of one album play in a row. Track gain applies to one track
// between albums. The snapshot reports the gain each track plays at, and the stopped player reports
// none.
func TestReplayGainAuto(t *testing.T) {
	t.Parallel()

	h := newHarness(t, uniform(100, "x1", "x2", "y1", "z1", "z2"))
	ctx := t.Context()

	require.NoError(t, h.c.SetReplayGain(ctx, replaygain.Settings{Mode: replaygain.ModeAuto, Preamp: 1, Fallback: 0, Clip: false}))
	require.NoError(t, h.c.Play(ctx, []queue.Item{
		onAlbum("x1", "X", dbGain(-7, -6)), onAlbum("x2", "X", dbGain(-5, -6)), onAlbum("y1", "Y", dbGain(-3, -2)),
		onAlbum("z1", "Z", dbGain(-9, -8)), onAlbum("z2", "Z", dbGain(-4, -8)),
	}, 0))

	// want lists each track with the source and dB it plays at.
	want := []struct {
		ref    string
		source replaygain.Source
		db     float64
	}{
		{ref: "x1", source: replaygain.SourceAlbum, db: -5},
		{ref: "x2", source: replaygain.SourceAlbum, db: -5},
		{ref: "y1", source: replaygain.SourceTrack, db: -2},
		{ref: "z1", source: replaygain.SourceAlbum, db: -7},
		{ref: "z2", source: replaygain.SourceAlbum, db: -7},
	}

	st := h.settle(t)

	for i, w := range want {
		if i > 0 {
			st = h.play(t, 100)
		}

		require.Equal(t, w.ref, current(&st))
		assert.Equal(t, replaygain.Applied{DB: w.db, Peak: 0, Source: w.source, Limited: false}, st.Gain, w.ref)
	}

	require.NoError(t, h.c.Stop(ctx))

	st = h.settle(t)
	assert.Equal(t, replaygain.Applied{}, st.Gain, "a stopped player applies no gain")
}

// TestReplayGainSamples covers the gain being applied to the samples. A track plays at its gain
// from its first frame. The next track plays at its own gain from its first frame, which switches
// the gain on the exact frame of the gapless change.
func TestReplayGainSamples(t *testing.T) {
	t.Parallel()

	h := newHarness(t, uniform(100, "a", "b"))
	ctx := t.Context()

	require.NoError(t, h.c.SetReplayGain(ctx, replaygain.Settings{Mode: replaygain.ModeTrack, Preamp: 0, Fallback: -12, Clip: false}))
	require.NoError(t, h.c.Play(ctx, []queue.Item{onAlbum("a", "", dbGain(-6, 0)), onAlbum("b", "", audio.Gain{})}, 0))
	h.settle(t)

	out := h.sink.Advance(150)
	require.Len(t, out, 150)

	for i := range 100 {
		require.InDelta(t, factor(-6), out[i][1], 1e-12, "frame %d of a", i)
	}

	for i := 100; i < 150; i++ {
		require.InDelta(t, factor(-12), out[i][1], 1e-12, "frame %d: b has no gain, so it plays at the fallback", i)
	}
}

// TestSetReplayGainLive covers changing the settings while a track plays:
//   - the frames already read ahead keep the gain set before.
//   - the track being decoded then ramps to its new gain over 50 ms and holds it.
//   - the track queued next takes its new gain at once.
//   - the snapshot reports the new gain straight away.
func TestSetReplayGainLive(t *testing.T) {
	t.Parallel()

	h := newHarness(t, uniform(400, "a", "b"))
	ctx := t.Context()

	require.NoError(t, h.c.Play(ctx, []queue.Item{onAlbum("a", "", dbGain(-6, -3)), onAlbum("b", "", dbGain(-9, -3))}, 0))
	h.settle(t)

	before := h.sink.Advance(100)
	for i := range before {
		require.InDelta(t, 1, before[i][1], 0, "frame %d: ReplayGain starts off", i)
	}

	require.NoError(t, h.c.SetReplayGain(ctx, replaygain.Settings{Mode: replaygain.ModeTrack, Preamp: 0, Fallback: 0, Clip: false}))

	st := h.settle(t)
	assert.Equal(t, replaygain.Applied{DB: -6, Peak: 0, Source: replaygain.SourceTrack, Limited: false}, st.Gain)

	out := h.sink.Advance(300)
	target := factor(-6)

	start := 0
	for start < len(out) && out[start][1] == 1 {
		start++
	}

	assert.Equal(t, testAhead, start, "the frames read ahead before the change keep the old gain")

	for i := range 50 {
		require.InDelta(t, 1+(target-1)*float64(i+1)/50, out[start+i][1], 1e-12, "ramp frame %d", i)
	}

	assert.InDelta(t, target, out[start+49][1], 0, "the ramp ends on exactly the new gain")

	for i := start + 50; i < len(out); i++ {
		require.InDelta(t, target, out[i][1], 0, "frame %d after the ramp", i)
	}

	next := h.sink.Advance(10)
	for i := range next {
		require.InDelta(t, factor(-9), next[i][1], 1e-12, "frame %d: the next track plays at its new gain", i)
	}
}

// TestSetEqualizerLive covers the equalizer's curve while a track plays. Once the frames read ahead
// have played, the output plays through the curve. A nil curve plays the track as it is again.
func TestSetEqualizerLive(t *testing.T) {
	t.Parallel()

	h := newHarness(t, uniform(1000, "a"))
	ctx := t.Context()

	require.NoError(t, h.c.Play(ctx, []queue.Item{onAlbum("a", "", dbGain(-6, -3))}, 0))
	h.settle(t)
	h.sink.Advance(100)

	require.NoError(t, h.c.SetEqualizer(ctx, &eq.Curve{Gains: [eq.Bands]float64{}, Preamp: -6}))
	h.settle(t)

	out := h.sink.Advance(testAhead + 10)
	for i := testAhead; i < len(out); i++ {
		require.InDelta(t, factor(-6), out[i][1], 1e-12, "frame %d through the curve", i)
	}

	require.NoError(t, h.c.SetEqualizer(ctx, nil))
	h.settle(t)

	out = h.sink.Advance(testAhead + 10)
	for i := testAhead; i < len(out); i++ {
		require.InDelta(t, 1, out[i][1], 1e-12, "frame %d as it is", i)
	}
}

// TestQueueEditsKeepPlayingGain covers the track being decoded keeping its level through queue
// edits in auto mode.
//
// Shuffling, moving, and clearing leave it without its album beside it. It still plays on at its
// album gain to the end, frame for frame. A change of the settings still works its gain out again
// and ramps to it.
func TestQueueEditsKeepPlayingGain(t *testing.T) {
	t.Parallel()

	h := newHarness(t, uniform(1000, "x1", "x2", "y1"))
	ctx := t.Context()
	auto := replaygain.Settings{Mode: replaygain.ModeAuto, Preamp: 0, Fallback: 0, Clip: false}

	require.NoError(t, h.c.SetReplayGain(ctx, auto))
	require.NoError(t, h.c.Play(ctx, []queue.Item{
		onAlbum("x1", "X", dbGain(-7, -6)), onAlbum("x2", "X", dbGain(-5, -6)), onAlbum("y1", "Y", dbGain(-3, -2)),
	}, 0))

	album := replaygain.Applied{DB: -6, Peak: 0, Source: replaygain.SourceAlbum, Limited: false}

	st := h.settle(t)
	require.Equal(t, album, st.Gain)

	h.sink.Advance(100)

	require.NoError(t, h.c.SetShuffle(ctx, true))
	require.NoError(t, h.c.Move(ctx, st.Queue[1].ID, 5))
	require.NoError(t, h.c.Clear(ctx))

	st = h.settle(t)
	require.Len(t, st.Queue, 1)
	assert.Equal(t, album, st.Gain, "queue edits leave the playing track's gain as it is")

	out := h.sink.Advance(200)
	for i := range out {
		require.InDelta(t, factor(-6), out[i][1], 0, "frame %d keeps the album gain exactly", i)
	}

	auto.Preamp = 2
	require.NoError(t, h.c.SetReplayGain(ctx, auto))

	st = h.settle(t)
	assert.Equal(t, replaygain.Applied{DB: -5, Peak: 0, Source: replaygain.SourceTrack, Limited: false}, st.Gain,
		"a settings change works the gain out again, now without the album beside it")

	out = h.sink.Advance(200)
	assert.InDelta(t, factor(-6), out[0][1], 0, "the frames read ahead keep the old gain")
	assert.InDelta(t, factor(-5), out[len(out)-1][1], 0, "the track ramps to its new gain")
}

// TestSetReplayGainIgnoresRemoved covers a settings change while the playing track's entry has left
// the queue.
//
// After Clear, which removes every entry but the current one, the track's gain follows the
// settings. Once the entry is gone, a change leaves the track at the gain it plays at.
func TestSetReplayGainIgnoresRemoved(t *testing.T) {
	t.Parallel()

	h := newHarness(t, uniform(400, "a"))
	ctx := t.Context()

	require.NoError(t, h.c.SetReplayGain(ctx, replaygain.Settings{Mode: replaygain.ModeTrack, Preamp: 0, Fallback: 0, Clip: false}))
	require.NoError(t, h.c.Play(ctx, []queue.Item{onAlbum("a", "", dbGain(-6, -3))}, 0))
	h.settle(t)

	// Clear leaves the current entry in the queue, and its track's gain still follows the settings.
	require.NoError(t, h.c.Clear(ctx))
	require.NoError(t, h.c.SetReplayGain(ctx, replaygain.Settings{Mode: replaygain.ModeAlbum, Preamp: 0, Fallback: 0, Clip: false}))

	st := h.settle(t)
	assert.Equal(t, replaygain.Applied{DB: -3, Peak: 0, Source: replaygain.SourceAlbum, Limited: false}, st.Gain)

	err := h.c.do(ctx, func(context.Context) error {
		cur, _ := h.c.engine.Tracks()
		h.c.queue.Keep(0)
		h.c.gains.Set(replaygain.Settings{Mode: replaygain.ModeTrack})
		h.c.syncGain()

		assert.Equal(t, replaygain.Applied{DB: -3, Peak: 0, Source: replaygain.SourceAlbum, Limited: false}, h.c.gains.Of(cur),
			"a track whose entry left the queue keeps its gain")

		return nil
	})
	require.NoError(t, err)
}

// onAlbum returns a queue item of the test source on an album, with gain data.
//
// Parameters:
//   - ref: the item's ref.
//   - album: the album's ref, or "" for none.
//   - gain: the gain data.
//
// Returns:
//   - queue.Item: the item.
func onAlbum(ref, album string, gain audio.Gain) queue.Item {
	return queue.Item{Source: "test", Ref: ref, Title: ref, AlbumRef: album, Gain: gain}
}

// dbGain returns gain data with a track gain and an album gain in dB, and no peaks.
//
// Parameters:
//   - track: the track gain.
//   - album: the album gain.
//
// Returns:
//   - audio.Gain: the gain data.
func dbGain(track, album float64) audio.Gain {
	return audio.Gain{TrackGain: track, AlbumGain: album, TrackGainKnown: true, AlbumGainKnown: true}
}

// factor returns the sample multiplier of a gain in dB.
//
// Parameters:
//   - db: the gain.
//
// Returns:
//   - float64: the multiplier.
func factor(db float64) float64 {
	return math.Pow(10, db/20)
}
