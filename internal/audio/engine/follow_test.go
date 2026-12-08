// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package engine

import (
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/internal/audio/output"
)

// The rates the following engine's tests play at, each one a rate a track plays at on its own.
const (
	// cdRate is CD audio's rate.
	cdRate = 44_100
	// hiRate is a high resolution rate.
	hiRate = 96_000
)

// TestFollowingEngineSwitchesBetweenTracks covers a track at another rate after the current one.
// The current track plays to its end. The engine requests the next track's rate and streams
// silence until it is set. The next track then plays at its own rate, without resampling.
func TestFollowingEngineSwitchesBetweenTracks(t *testing.T) {
	t.Parallel()

	e := followingEngine(cdRate)
	trackA, _ := seqTrack(1, 1500, cdRate)
	trackB, _ := seqTrack(2, 700, hiRate)

	e.Load(trackA, 0)
	e.EnqueueAt(trackB, 0)
	assert.Zero(t, e.WantRate(), "the output runs at the first track's rate")

	out := pull(e, 2000)

	for i, frame := range out {
		if i < 1500 {
			require.Equal(t, [2]float64{float64(i), 1}, frame, "frame %d", i)

			continue
		}

		require.Equal(t, [2]float64{}, frame, "frame %d waits for the switch", i)
	}

	assert.Equal(t, hiRate, e.WantRate())

	e.SetRate(hiRate)
	assert.Zero(t, e.WantRate())
	assert.Equal(t, hiRate, e.rate)

	out = pull(e, 700)
	for i, frame := range out {
		require.Equal(t, [2]float64{float64(i), 2}, frame, "frame %d plays at the track's own rate", i)
	}

	// 350 frames at 96 kHz last 3.645833 ms.
	assert.Equal(t, Position{Track: trackB, Elapsed: 3_645_833 * time.Nanosecond}, e.Position(350),
		"the silence before the switch is not part of the track, and its frames are at its rate")
}

// TestFollowingEngineGaplessAtOneRate covers tracks at the rate the output runs at. They join
// without a gap, and the engine requests no switch.
func TestFollowingEngineGaplessAtOneRate(t *testing.T) {
	t.Parallel()

	e := followingEngine(hiRate)
	trackA, _ := seqTrack(1, 1500, hiRate)
	trackB, _ := seqTrack(2, 700, hiRate)

	e.Load(trackA, 0)
	e.EnqueueAt(trackB, 0)

	out := pull(e, 2200)
	assert.Equal(t, [2]float64{1499, 1}, out[1499])
	assert.Equal(t, [2]float64{0, 2}, out[1500], "the next track starts on the next frame")
	assert.Zero(t, e.WantRate())
}

// TestFollowingEngineLoadAtAnotherRate covers loading a track at another rate, as a skip does.
// The engine requests its rate at once, and the track's position counts from the switch.
func TestFollowingEngineLoadAtAnotherRate(t *testing.T) {
	t.Parallel()

	e := followingEngine(cdRate)
	track, _ := seqTrack(1, 5000, hiRate)

	e.Load(track, 0)
	assert.Equal(t, hiRate, e.WantRate())

	silence := pull(e, 300)
	assert.Equal(t, make([][2]float64, 300), silence)

	e.SetRate(hiRate)
	assert.Equal(t, Position{Track: track, Elapsed: 0}, e.Position(0), "the track has not been heard yet")

	pull(e, 960)
	assert.Equal(t, Position{Track: track, Elapsed: 10 * time.Millisecond}, e.Position(0), "960 frames at 96 kHz")
}

// TestFollowingEngineResamplesToTheOpenedRate covers an output that opened at another rate than
// the track asked for: the track plays resampled to it.
func TestFollowingEngineResamplesToTheOpenedRate(t *testing.T) {
	t.Parallel()

	e := followingEngine(cdRate)
	track, _ := seqTrack(1, hiRate/10, hiRate)

	e.Load(track, 0)
	e.SetRate(48_000)
	assert.Zero(t, e.WantRate())

	frames := 0

	for range 20 {
		buf := make([][2]float64, 1000)
		e.Stream(buf)

		if cur, _ := e.Tracks(); cur != nil {
			frames += len(buf)
		}
	}

	assert.InDelta(t, 4800, frames, 1000, "a tenth of a second of the track at 48 kHz")
}

// TestFollowingEngineUnplayableRate covers a track at 4 kHz, below the 8 kHz that is the lowest
// rate an output plays on its own. The track plays resampled to the default rate.
func TestFollowingEngineUnplayableRate(t *testing.T) {
	t.Parallel()

	e := followingEngine(cdRate)
	track, _ := seqTrack(1, 100, 4000)

	e.Load(track, 0)
	assert.Equal(t, output.DefaultSampleRate, track.rate)
	assert.Zero(t, e.WantRate(), "the output runs at the default rate already")
}

// TestEngineFollowsNoRate covers an engine that resamples to its one rate: it never asks for
// another one.
func TestEngineFollowsNoRate(t *testing.T) {
	t.Parallel()

	e := newEngine(cdRate)
	track, _ := seqTrack(1, 100, hiRate)

	e.Load(track, 0)
	assert.Zero(t, e.WantRate())
	assert.Equal(t, cdRate, e.DecodeRate())
	assert.Equal(t, cdRate, track.rate)
}
