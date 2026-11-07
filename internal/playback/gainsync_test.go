// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package playback

import (
	"context"
	"math"
	"math/rand/v2"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/internal/audio"
)

// onAlbum returns a queue item of the test source on an album, with gain data.
//
// Parameters:
//   - ref: the item's ref.
//   - album: the album's ref, or "" for none.
//   - gain: the gain data.
//
// Returns:
//   - Item: the item.
func onAlbum(ref, album string, gain audio.Gain) Item {
	return Item{Source: "test", Ref: ref, Title: ref, AlbumRef: album, Gain: gain}
}

// dbGain returns gain data with a track gain and an album gain in dB and no peaks.
//
// Parameters:
//   - track: the track gain.
//   - album: the album gain.
//
// Returns:
//   - Gain: the gain data.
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

// TestBesideAlbum covers the auto mode's album test. An entry plays beside its album when the
// entry before or after it in the play order is on the same album. Albums match by album ref
// within one source, or by album title for entries queued without a ref. Entries without an
// album, entries of another source, and entries the play order moved apart are not.
func TestBesideAlbum(t *testing.T) {
	t.Parallel()

	q := newQueue(rand.New(rand.NewPCG(1, 2)))
	q.add([]Item{
		onAlbum("a1", "A", audio.Gain{}), onAlbum("a2", "A", audio.Gain{}), onAlbum("b1", "B", audio.Gain{}),
		{Source: "other", Ref: "x1", AlbumRef: "B"},
		{Source: "test", Ref: "t1", Album: "Mezzanine"},
		{Source: "test", Ref: "t2", Album: "Mezzanine"},
		{Source: "test", Ref: "n1"},
		{Source: "test", Ref: "n2"},
	})

	got := map[string]bool{}
	for _, entry := range q.ordered() {
		got[entry.Item.Ref] = q.besideAlbum(entry.ID)
	}

	assert.Equal(t, map[string]bool{
		"a1": true, "a2": true, "b1": false, "x1": false, "t1": true, "t2": true, "n1": false, "n2": false,
	}, got)

	require.True(t, q.move(2, 2), "a2 moves after b1")
	assert.False(t, q.besideAlbum(1), "a1 no longer plays beside a2")
	assert.False(t, q.besideAlbum(99), "an entry that is not queued")
}

// TestReplayGainAuto covers auto mode across album boundaries as the queue plays. Album gain
// applies while two tracks of one album play in a row. Track gain applies to a single track
// between albums. The snapshot reports the gain each track plays at, and the stopped player
// reports none.
func TestReplayGainAuto(t *testing.T) {
	t.Parallel()

	h := newHarness(t, uniform(100, "x1", "x2", "y1", "z1", "z2"))
	ctx := t.Context()

	require.NoError(t, h.c.SetReplayGain(ctx, GainSettings{Mode: GainAuto, Preamp: 1, Fallback: 0, Clip: false}))
	require.NoError(t, h.c.Play(ctx, []Item{
		onAlbum("x1", "X", dbGain(-7, -6)), onAlbum("x2", "X", dbGain(-5, -6)), onAlbum("y1", "Y", dbGain(-3, -2)),
		onAlbum("z1", "Z", dbGain(-9, -8)), onAlbum("z2", "Z", dbGain(-4, -8)),
	}, 0))

	// want lists each track with the source and dB it plays at.
	want := []struct {
		ref    string
		source GainSource
		db     float64
	}{
		{ref: "x1", source: GainFromAlbum, db: -5},
		{ref: "x2", source: GainFromAlbum, db: -5},
		{ref: "y1", source: GainFromTrack, db: -2},
		{ref: "z1", source: GainFromAlbum, db: -7},
		{ref: "z2", source: GainFromAlbum, db: -7},
	}

	st := h.settle(t)

	for i, w := range want {
		if i > 0 {
			st = h.play(t, 100)
		}

		require.Equal(t, w.ref, current(&st))
		assert.Equal(t, AppliedGain{DB: w.db, Peak: 0, Source: w.source, Limited: false}, st.Gain, w.ref)
	}

	require.NoError(t, h.c.Stop(ctx))

	st = h.settle(t)
	assert.Equal(t, AppliedGain{}, st.Gain, "a stopped player applies no gain")
}

// TestReplayGainSamples covers the gain reaching the samples. A track plays at its gain from its
// first frame. The next track plays at its own gain from its first frame, so the gain switches
// on the exact frame of the gapless change.
func TestReplayGainSamples(t *testing.T) {
	t.Parallel()

	h := newHarness(t, uniform(100, "a", "b"))
	ctx := t.Context()

	require.NoError(t, h.c.SetReplayGain(ctx, GainSettings{Mode: GainTrack, Preamp: 0, Fallback: -12, Clip: false}))
	require.NoError(t, h.c.Play(ctx, []Item{onAlbum("a", "", dbGain(-6, 0)), onAlbum("b", "", audio.Gain{})}, 0))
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

	require.NoError(t, h.c.Play(ctx, []Item{onAlbum("a", "", dbGain(-6, -3)), onAlbum("b", "", dbGain(-9, -3))}, 0))
	h.settle(t)

	before := h.sink.Advance(100)
	for i := range before {
		require.InDelta(t, 1, before[i][1], 0, "frame %d: ReplayGain starts off", i)
	}

	require.NoError(t, h.c.SetReplayGain(ctx, GainSettings{Mode: GainTrack, Preamp: 0, Fallback: 0, Clip: false}))

	st := h.settle(t)
	assert.Equal(t, AppliedGain{DB: -6, Peak: 0, Source: GainFromTrack, Limited: false}, st.Gain)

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

// TestQueueEditsKeepPlayingGain covers the track being decoded keeping its level through queue
// edits in auto mode. Shuffling, moving and clearing leave it without its album beside it. It
// still plays on at its album gain to the end, frame for frame. A change of the settings still
// works its gain out again and ramps to it.
func TestQueueEditsKeepPlayingGain(t *testing.T) {
	t.Parallel()

	h := newHarness(t, uniform(1000, "x1", "x2", "y1"))
	ctx := t.Context()
	auto := GainSettings{Mode: GainAuto, Preamp: 0, Fallback: 0, Clip: false}

	require.NoError(t, h.c.SetReplayGain(ctx, auto))
	require.NoError(t, h.c.Play(ctx, []Item{
		onAlbum("x1", "X", dbGain(-7, -6)), onAlbum("x2", "X", dbGain(-5, -6)), onAlbum("y1", "Y", dbGain(-3, -2)),
	}, 0))

	album := AppliedGain{DB: -6, Peak: 0, Source: GainFromAlbum, Limited: false}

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
	assert.Equal(t, AppliedGain{DB: -5, Peak: 0, Source: GainFromTrack, Limited: false}, st.Gain,
		"a settings change works the gain out again, now without the album beside it")

	out = h.sink.Advance(200)
	assert.InDelta(t, factor(-6), out[0][1], 0, "the frames read ahead keep the old gain")
	assert.InDelta(t, factor(-5), out[len(out)-1][1], 0, "the track ramps to its new gain")
}

// TestSetReplayGainIgnoresRemoved covers a settings change while the playing entry has left the
// queue: its track keeps the gain it plays at.
func TestSetReplayGainIgnoresRemoved(t *testing.T) {
	t.Parallel()

	h := newHarness(t, uniform(400, "a"))
	ctx := t.Context()

	require.NoError(t, h.c.SetReplayGain(ctx, GainSettings{Mode: GainTrack, Preamp: 0, Fallback: 0, Clip: false}))
	require.NoError(t, h.c.Play(ctx, []Item{onAlbum("a", "", dbGain(-6, -3))}, 0))
	h.settle(t)

	// Clearing keeps the current entry, so the queue holds a and its gain still follows it.
	require.NoError(t, h.c.Clear(ctx))
	require.NoError(t, h.c.SetReplayGain(ctx, GainSettings{Mode: GainAlbum, Preamp: 0, Fallback: 0, Clip: false}))

	st := h.settle(t)
	assert.Equal(t, AppliedGain{DB: -3, Peak: 0, Source: GainFromAlbum, Limited: false}, st.Gain)

	err := h.c.do(ctx, func(context.Context) error {
		cur, _ := h.c.engine.Tracks()
		h.c.queue.keep(0)
		h.c.gain = GainSettings{Mode: GainTrack}
		h.c.syncGain()

		assert.Equal(t, AppliedGain{DB: -3, Peak: 0, Source: GainFromAlbum, Limited: false}, h.c.applied[cur].gain,
			"a track whose entry left the queue keeps its gain")

		return nil
	})
	require.NoError(t, err)
}
