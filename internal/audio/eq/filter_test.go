// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package eq

import (
	"math"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// rate is the sample rate the tests filter at.
const rate = 48000

// sine returns a second of a sine at a frequency and an amplitude, the same on both channels.
//
// Parameters:
//   - freq: the frequency in Hz.
//   - at: the sample rate in Hz.
//
// Returns:
//   - [][2]float64: the frames.
func sine(freq float64, at int) [][2]float64 {
	frames := make([][2]float64, at)
	for i := range frames {
		v := 0.5 * math.Sin(2*math.Pi*freq*float64(i)/float64(at))
		frames[i] = [2]float64{v, v}
	}

	return frames
}

// level returns the change in dB that filtering a sine through a curve makes, measured over the
// second half, after the filters have settled. The sine is filtered in chunks of 1,024 frames, as
// the audio thread hands them over.
//
// Parameters:
//   - t: the test.
//   - curve: the curve, or nil.
//   - freq: the sine's frequency in Hz.
//   - at: the sample rate in Hz.
//
// Returns:
//   - float64: the change in dB.
func level(t *testing.T, curve *Curve, freq float64, at int) float64 {
	t.Helper()

	in := sine(freq, at)
	out := sine(freq, at)

	var f Filter

	for start := 0; start < len(out); start += 1024 {
		f.Apply(out[start:min(start+1024, len(out))], curve, at)
	}

	var before, after float64

	for i := len(in) / 2; i < len(in); i++ {
		require.False(t, math.IsNaN(out[i][0]) || math.IsInf(out[i][0], 0), "frame %d is a number", i)
		assert.InDelta(t, out[i][0], out[i][1], 1e-12, "both channels filter alike")

		before += in[i][0] * in[i][0]
		after += out[i][0] * out[i][0]
	}

	return 10 * math.Log10(after/before)
}

// TestApplyPassesFlat covers a nil curve and a flat curve, which leave the frames exactly as they
// are.
func TestApplyPassesFlat(t *testing.T) {
	t.Parallel()

	for _, curve := range []*Curve{nil, {Gains: [Bands]float64{}, Preamp: 0}} {
		frames := sine(1000, rate)
		want := sine(1000, rate)

		var f Filter

		f.Apply(frames, curve, rate)
		assert.Equal(t, want, frames)
	}
}

// TestApplyBands covers what a curve does to sines at the bands' centers:
//   - a cut lowers its band by its gain and leaves a band two octaves away within 1 dB.
//   - a boost raises its band by its gain, less the boost itself, which the guard takes off the
//     whole sound: the band plays at its former level and the rest is lowered.
//   - the preamp raises or lowers everything.
//   - a band past 45% of the rate is left out, and takes nothing off the rest.
func TestApplyBands(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name  string
		curve Curve
		freq  float64
		at    int
		want  float64
	}{
		{name: "cut", curve: Curve{Gains: [Bands]float64{5: -6}}, freq: 1000, at: rate, want: -6},
		{name: "cut far away", curve: Curve{Gains: [Bands]float64{5: -6}}, freq: 4000, at: rate, want: 0},
		{name: "boost", curve: Curve{Gains: [Bands]float64{5: 6}}, freq: 1000, at: rate, want: 0},
		{name: "boost far away", curve: Curve{Gains: [Bands]float64{5: 6}}, freq: 63, at: rate, want: -6},
		{name: "preamp", curve: Curve{Preamp: -4}, freq: 250, at: rate, want: -4},
		{name: "preamp and cut", curve: Curve{Gains: [Bands]float64{2: -3}, Preamp: 2}, freq: 125, at: rate, want: -1},
		{name: "past the rate", curve: Curve{Gains: [Bands]float64{9: 12}}, freq: 1000, at: 16000, want: 0},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			assert.InDelta(t, tt.want, level(t, &tt.curve, tt.freq, tt.at), 1)
		})
	}
}

// TestApplyFollows covers a filter handed a new curve or a new rate between chunks: it filters
// the next chunk through it, and a filter handed a nil curve passes the frames on again.
func TestApplyFollows(t *testing.T) {
	t.Parallel()

	var f Filter

	cut := Curve{Gains: [Bands]float64{}, Preamp: -6}
	frames := [][2]float64{{1, 1}}
	f.Apply(frames, &cut, rate)
	assert.InDelta(t, 0.5, frames[0][0], 0.01)

	louder := Curve{Gains: [Bands]float64{}, Preamp: 6}
	frames = [][2]float64{{0.25, 0.25}}
	f.Apply(frames, &louder, 44100)
	assert.InDelta(t, 0.5, frames[0][0], 0.01)

	frames = [][2]float64{{0.25, 0.25}}
	f.Apply(frames, nil, 44100)
	assert.Equal(t, [][2]float64{{0.25, 0.25}}, frames)
}

// TestApplyRingsOut covers a filter fed silence after sound: its state rings out to exactly 0.
func TestApplyRingsOut(t *testing.T) {
	t.Parallel()

	curve := Curve{Gains: [Bands]float64{0: 12, 9: -12}, Preamp: 0}

	var f Filter

	f.Apply(sine(31, rate), &curve, rate)

	silence := make([][2]float64, 1024)
	for range 2000 {
		clear(silence)
		f.Apply(silence, &curve, rate)
	}

	for _, band := range f.active[:f.count] {
		assert.Equal(t, [2][2]float64{}, f.sections[band].state, "band %d", band)
	}
}
