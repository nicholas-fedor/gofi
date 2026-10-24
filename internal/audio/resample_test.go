// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package audio

import (
	"math"
	"testing"

	"github.com/gopxl/beep/v2"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// tones is a source of the sum of sine waves of one amplitude at a rate, for a set length.
type tones struct {
	// freqs are the waves' frequencies in Hz.
	freqs []float64
	// rate is the source's rate in Hz.
	rate float64
	// amp is each wave's amplitude.
	amp float64
	// at is the next frame.
	at int
	// left is how many frames remain.
	left int
}

// noise is a source of the same pseudo-random frames for a set length.
type noise struct {
	// seed starts the frames.
	seed uint64
	// left is how many frames remain.
	left int
}

// Stream fills samples with frames until the length runs out.
//
// Parameters:
//   - samples: where the frames go.
//
// Returns:
//   - int: how many frames were filled.
//   - bool: false once the length ran out.
func (n *noise) Stream(samples [][2]float64) (int, bool) {
	count := min(len(samples), n.left)

	for i := range samples[:count] {
		n.seed = n.seed*6364136223846793005 + 1442695040888963407
		samples[i] = [2]float64{float64(n.seed>>40)/float64(1<<24)*2 - 1, float64(n.seed>>16&0xffffff)/float64(1<<24)*2 - 1}
	}

	n.left -= count

	return count, count > 0
}

// Err returns nil.
//
// Returns:
//   - error: nil.
func (n *noise) Err() error { return nil }

// Stream fills samples with the sum of the waves until the length runs out.
//
// Parameters:
//   - samples: where the frames go.
//
// Returns:
//   - int: how many frames were filled.
//   - bool: false once the length ran out.
func (w *tones) Stream(samples [][2]float64) (int, bool) {
	count := min(len(samples), w.left)

	for i := range samples[:count] {
		var sum float64

		for _, freq := range w.freqs {
			sum += w.amp * math.Sin(2*math.Pi*freq*float64(w.at)/w.rate)
		}

		samples[i] = [2]float64{sum, -sum}
		w.at++
	}

	w.left -= count

	return count, count > 0
}

// Err returns nil.
//
// Returns:
//   - error: nil.
func (w *tones) Err() error { return nil }

// rms returns the root mean square of the left channel of frames, leaving out skip frames at
// each end, where a wave that starts or stops at once is not band-limited.
//
// Parameters:
//   - frames: the frames.
//   - skip: how many frames to leave out at each end.
//
// Returns:
//   - float64: the level.
func rms(frames [][2]float64, skip int) float64 {
	var sum float64

	middle := frames[skip : len(frames)-skip]
	for _, frame := range middle {
		sum += frame[0] * frame[0]
	}

	return math.Sqrt(sum / float64(len(middle)))
}

// drainAll reads a stream to its end in reads of size frames.
//
// Parameters:
//   - s: the stream.
//   - size: the frames a read asks for.
//
// Returns:
//   - [][2]float64: every frame.
func drainAll(s beep.Streamer, size int) [][2]float64 {
	var out [][2]float64

	buf := make([][2]float64, size)

	for {
		n, ok := s.Stream(buf)
		out = append(out, buf[:n]...)

		if !ok {
			return out
		}
	}
}

// TestResamplerStopband covers what lies above the lower rate's Nyquist frequency being filtered
// out before it can fold back into the audible band: ultrasonic waves in a 192 kHz stream, as
// high resolution recordings carry, come out at least 80 dB down at 96 kHz and at 44.1 kHz.
func TestResamplerStopband(t *testing.T) {
	t.Parallel()

	for _, tc := range []struct {
		name  string
		to    beep.SampleRate
		freqs []float64
	}{
		{name: "to 96k", to: 96_000, freqs: []float64{52_000, 60_000, 75_000, 90_000}},
		{name: "to 48k", to: 48_000, freqs: []float64{26_000, 40_000, 60_000}},
		{name: "to 44.1k", to: 44_100, freqs: []float64{24_000, 30_000, 52_000, 90_000}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			const from, frames = 192_000, 96_000

			src := &tones{freqs: tc.freqs, rate: from, amp: 0.2, at: 0, left: frames}
			in := rms(drainAll(&tones{freqs: tc.freqs, rate: from, amp: 0.2, at: 0, left: frames}, 4096), 0)
			out := rms(drainAll(newResampler(from, tc.to, src), 4096), 500)

			assert.Less(t, 20*math.Log10(out/in), -80.0, "the ultrasonic band folds back")
		})
	}
}

// TestResamplerPassband covers the audible band passing through flat, to within 0.01 dB,
// converting down from 192 kHz and 96 kHz and up from 44.1 kHz.
func TestResamplerPassband(t *testing.T) {
	t.Parallel()

	for _, tc := range []struct {
		name     string
		from, to beep.SampleRate
		freq     float64
	}{
		{name: "192k to 44.1k at 1 kHz", from: 192_000, to: 44_100, freq: 1_000},
		{name: "192k to 44.1k at 18 kHz", from: 192_000, to: 44_100, freq: 18_000},
		{name: "192k to 96k at 40 kHz", from: 192_000, to: 96_000, freq: 40_000},
		{name: "96k to 48k at 20 kHz", from: 96_000, to: 48_000, freq: 20_000},
		{name: "44.1k to 96k at 19 kHz", from: 44_100, to: 96_000, freq: 19_000},
		{name: "44.1k to 192k at 1 kHz", from: 44_100, to: 192_000, freq: 1_000},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			frames := int(tc.from) / 2
			src := &tones{freqs: []float64{tc.freq}, rate: float64(tc.from), amp: 0.5, at: 0, left: frames}
			out := rms(drainAll(newResampler(tc.from, tc.to, src), 4096), 1000)

			assert.InDelta(t, 0, 20*math.Log10(out/(0.5/math.Sqrt2)), 0.01, "the wave keeps its level")
		})
	}
}

// TestResamplerLength covers the frames made: as many as the ratio gives, the same whatever size
// the reads are, and none for an empty stream.
func TestResamplerLength(t *testing.T) {
	t.Parallel()

	for _, tc := range []struct {
		name     string
		from, to beep.SampleRate
		frames   int
	}{
		{name: "down 192k", from: 192_000, to: 44_100, frames: 10_000},
		{name: "down 48k", from: 48_000, to: 44_100, frames: 3_001},
		{name: "up 22k", from: 22_050, to: 44_100, frames: 2_049},
		{name: "short", from: 48_000, to: 44_100, frames: 3},
		{name: "empty", from: 96_000, to: 44_100, frames: 0},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			whole := drainAll(newResampler(tc.from, tc.to, &noise{seed: 7, left: tc.frames}), 4096)
			want := math.Ceil(float64(tc.frames) * float64(tc.to) / float64(tc.from))
			assert.InDelta(t, want, len(whole), 1)

			for _, read := range []int{1, 333} {
				assert.Equal(t, whole, drainAll(newResampler(tc.from, tc.to, &noise{seed: 7, left: tc.frames}), read))
			}
		})
	}
}

// TestResamplerKeepsLevelAtEdges covers a track's first and last frames: the stream is mirrored
// at its edges, so a level that holds up to the end, as at a gapless change of track, still
// holds in the last frames made rather than fading toward silence.
func TestResamplerKeepsLevelAtEdges(t *testing.T) {
	t.Parallel()

	src := &tones{freqs: []float64{0}, rate: 96_000, amp: 0, at: 0, left: 5_000}
	level := drainAll(beep.StreamerFunc(func(samples [][2]float64) (int, bool) {
		n, ok := src.Stream(samples)
		for i := range samples[:n] {
			samples[i] = [2]float64{0.5, -0.5}
		}

		return n, ok
	}), 64)
	require.Len(t, level, 5_000)

	out := drainAll(newResampler(96_000, 44_100, beep.StreamerFunc(func(samples [][2]float64) (int, bool) {
		n := copy(samples, level)
		level = level[n:]

		return n, n > 0
	})), 4096)

	for i, frame := range out {
		assert.InDelta(t, 0.5, frame[0], 1e-3, "frame %d of %d", i, len(out))
	}
}

// TestBesselI0 covers the Bessel function that shapes the filter's window, at known values.
func TestBesselI0(t *testing.T) {
	t.Parallel()

	assert.InDelta(t, 1.0, besselI0(0), 1e-12)
	assert.InDelta(t, 1.2660658777520082, besselI0(1), 1e-12)
	assert.InDelta(t, 1093.5883545113745, besselI0(9), 1e-9)
}

// TestResamplerStreamAllocs covers streaming without allocating, as the audio goroutine needs.
// testing.AllocsPerRun refuses a parallel test, so it runs alone.
func TestResamplerStreamAllocs(t *testing.T) {
	resampled := newResampler(192_000, 44_100, &noise{seed: 1, left: math.MaxInt})
	buf := make([][2]float64, 4096)

	assert.Zero(t, testing.AllocsPerRun(20, func() { resampled.Stream(buf) }))
}
