// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package engine

import (
	"math"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/internal/audio/eq"
)

// constFrames returns count frames whose samples are all value.
//
// Parameters:
//   - count: the number of frames.
//   - value: every sample's value.
//
// Returns:
//   - [][2]float64: the frames.
func constFrames(count int, value float64) [][2]float64 {
	frames := make([][2]float64, count)
	for i := range frames {
		frames[i] = [2]float64{value, -value}
	}

	return frames
}

// TestLevelApply covers the gain stage on a known buffer. A steady gain of 1 leaves every sample
// as it is. A steady gain multiplies every sample exactly. A ramp steps once per frame and ends
// on exactly its target, after which the gain does not change.
func TestLevelApply(t *testing.T) {
	t.Parallel()

	t.Run("unity", func(t *testing.T) {
		t.Parallel()

		frames := [][2]float64{{0.1, -0.7}, {1.5, 0}}
		lvl := level{gain: 1, target: 1, step: 0, left: 0}
		lvl.apply(frames)
		assert.Equal(t, [][2]float64{{0.1, -0.7}, {1.5, 0}}, frames)
	})

	t.Run("steady", func(t *testing.T) {
		t.Parallel()

		frames := [][2]float64{{0.5, -0.25}, {1, 0}}
		lvl := level{gain: 0.5, target: 0.5, step: 0, left: 0}
		lvl.apply(frames)
		assert.Equal(t, [][2]float64{{0.25, -0.125}, {0.5, 0}}, frames)
	})

	t.Run("ramp", func(t *testing.T) {
		t.Parallel()

		lvl := level{gain: 1, target: 1, step: 0, left: 0}
		lvl.rampTo(0.5, 4)

		frames := constFrames(6, 1)
		lvl.apply(frames)

		want := []float64{0.875, 0.75, 0.625, 0.5, 0.5, 0.5}
		for i, gain := range want {
			assert.InDelta(t, gain, frames[i][0], 1e-12, "frame %d", i)
			assert.InDelta(t, -gain, frames[i][1], 1e-12, "frame %d", i)
		}

		assert.Equal(t, level{gain: 0.5, target: 0.5, step: -0.125, left: 0}, lvl, "the ramp ends on its target")
	})

	t.Run("ramp across calls", func(t *testing.T) {
		t.Parallel()

		lvl := level{gain: 0, target: 0, step: 0, left: 0}
		lvl.rampTo(1, 4)

		first, second := constFrames(3, 1), constFrames(2, 1)
		lvl.apply(first)
		lvl.apply(second)

		assert.InDelta(t, 0.75, first[2][0], 1e-12)
		assert.InDelta(t, 1, second[0][0], 0, "the fourth frame plays at exactly the target")
		assert.InDelta(t, 1, second[1][0], 0)
	})
}

// TestLevelRampTo covers starting ramps. A ramp to the target already set changes nothing. A new
// target during a ramp ramps on from where the gain is. A call to set ends any ramp at once.
func TestLevelRampTo(t *testing.T) {
	t.Parallel()

	lvl := level{gain: 0.5, target: 0.5, step: 0, left: 0}
	lvl.rampTo(0.5, 10)
	assert.Equal(t, level{gain: 0.5, target: 0.5, step: 0, left: 0}, lvl)

	lvl.rampTo(1, 10)
	lvl.apply(constFrames(5, 1))
	assert.InDelta(t, 0.75, lvl.gain, 1e-12)

	lvl.rampTo(0.25, 2)
	assert.InDelta(t, -0.25, lvl.step, 1e-12, "the new ramp starts from the gain reached")

	lvl.set(2)
	assert.Equal(t, level{gain: 2, target: 2, step: 0, left: 0}, lvl)
}

// TestEngineGain covers the engine applying each track's own gain. A track plays at the gain it
// was made with from its first frame. The gain switches on the exact frame where the next track
// starts gaplessly. A change to the queued track applies at once. A change to the decoding track
// ramps over 50 ms of output.
func TestEngineGain(t *testing.T) {
	t.Parallel()

	e := newEngine(testRate)
	first, _ := seqTrack(1, 100, testRate)
	second, _ := seqTrack(2, 300, testRate)

	first.level.set(0.5)
	e.EnqueueAt(first, 0)
	e.EnqueueAt(second, 0)
	e.SetGain(second, 0.25)

	out := pull(e, 150)
	for i := range 100 {
		require.InDelta(t, 0.5*float64(i), out[i][0], 1e-12, "frame %d", i)
		require.InDelta(t, 0.5, out[i][1], 1e-12, "frame %d", i)
	}

	for i := 100; i < 150; i++ {
		require.InDelta(t, 0.25*float64(i-100), out[i][0], 1e-12, "frame %d", i)
		require.InDelta(t, 0.5, out[i][1], 1e-12, "frame %d: the second track's id 2 at gain 0.25", i)
	}

	e.SetGain(second, 0.75)
	assert.Equal(t, 50, e.rampFrames(), "50 ms at one frame per millisecond")

	out = pull(e, 60)
	for i := range 50 {
		require.InDelta(t, 2*(0.25+0.01*float64(i+1)), out[i][1], 1e-12, "ramp frame %d", i)
	}

	for i := 50; i < 60; i++ {
		require.InDelta(t, 2*0.75, out[i][1], 1e-12, "frame %d after the ramp", i)
	}
}

// TestEngineCurve covers the equalizer after the gain stage: the next chunk after SetCurve plays
// through the curve, on top of the track's gain, and a nil curve plays the frames as they are.
func TestEngineCurve(t *testing.T) {
	t.Parallel()

	e := newEngine(testRate)
	track, _ := seqTrack(2, 300, testRate)
	track.level.set(0.5)
	e.EnqueueAt(track, 0)

	half := eq.Curve{Gains: [eq.Bands]float64{}, Preamp: 20 * math.Log10(0.5)}
	e.SetCurve(&half)

	out := pull(e, 10)
	for i := range out {
		require.InDelta(t, 0.5*0.5*2, out[i][1], 1e-12, "frame %d at half the track's gain", i)
	}

	e.SetCurve(nil)

	out = pull(e, 10)
	for i := range out {
		require.InDelta(t, 0.5*2, out[i][1], 1e-12, "frame %d at the track's gain", i)
	}
}

// TestNewTrackGain covers a track made with a gain playing at it from its first frame, and the
// ramp length at real output rates.
func TestNewTrackGain(t *testing.T) {
	t.Parallel()

	unity, _ := seqTrack(1, 10, testRate)
	track := NewTrack(unity.Decoded(), 2)

	e := newEngine(testRate)
	e.EnqueueAt(track, 0)

	out := pull(e, 3)
	assert.InDelta(t, 2, out[0][1], 0)
	assert.InDelta(t, 2, out[1][0], 0)

	assert.Equal(t, 2205, newEngine(44100).rampFrames())
	assert.Equal(t, 2400, newEngine(48000).rampFrames())
	assert.Equal(t, 1, newEngine(1).rampFrames(), "a ramp takes at least one frame")
}
