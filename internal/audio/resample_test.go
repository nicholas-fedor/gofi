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

// TestResamplerMatchesBeep covers the resampler making the frames beep's resampler makes, to
// within rounding, up and down in rate, at the edges where the window is cut short, and for reads
// of any size, ending where beep's does.
func TestResamplerMatchesBeep(t *testing.T) {
	t.Parallel()

	for _, tc := range []struct {
		name     string
		from, to beep.SampleRate
		frames   int
		read     int
	}{
		{name: "down 96k", from: 96_000, to: 44_100, frames: 10_000, read: 4096},
		{name: "down 48k", from: 48_000, to: 44_100, frames: 3_001, read: 333},
		{name: "up 22k", from: 22_050, to: 44_100, frames: 2_049, read: 1},
		{name: "short", from: 48_000, to: 44_100, frames: 3, read: 64},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			want := drainAll(beep.Resample(resampleQuality, tc.from, tc.to, &noise{seed: 7, left: tc.frames}), tc.read)
			got := drainAll(newResampler(tc.from, tc.to, &noise{seed: 7, left: tc.frames}), tc.read)

			require.Len(t, got, len(want))

			for i := range want {
				for c := range 2 {
					if math.Abs(want[i][c]-got[i][c]) > 1e-12 {
						t.Fatalf("frame %d channel %d: beep %v, gofi %v", i, c, want[i][c], got[i][c])
					}
				}
			}
		})
	}
}

// TestResamplerOnPoint covers a frame that falls exactly on a source frame, which comes through
// as it is.
func TestResamplerOnPoint(t *testing.T) {
	t.Parallel()

	src := &noise{seed: 3, left: 100}
	first := drainAll(&noise{seed: 3, left: 100}, 100)

	got := drainAll(newResampler(44_100, 44_100, src), 100)
	require.Len(t, got, len(first))
	assert.InDeltaSlice(t, []float64{first[50][0], first[50][1]}, []float64{got[50][0], got[50][1]}, 1e-12)
}

// TestResamplerStreamAllocs covers streaming without allocating, as the audio goroutine needs.
// testing.AllocsPerRun refuses a parallel test, so it runs alone.
func TestResamplerStreamAllocs(t *testing.T) {
	resampled := newResampler(96_000, 44_100, &noise{seed: 1, left: math.MaxInt})
	buf := make([][2]float64, 4096)

	assert.Zero(t, testing.AllocsPerRun(20, func() { resampled.Stream(buf) }))
}
