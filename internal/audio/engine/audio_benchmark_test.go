// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package engine

import (
	"fmt"
	"testing"

	"github.com/gopxl/beep/v2"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/internal/audio/decode/check"
	"github.com/nicholas-fedor/gofi/internal/audio/output"
	"github.com/nicholas-fedor/gofi/internal/audio/resample"
)

// bytesPerFrame is the size of one interleaved float32 stereo frame, as a device takes it. The
// benchmarks report their throughput in it.
const bytesPerFrame = check.Channels * 4

// BenchmarkGain measures the gain stage on one chunk of 1,024 frames. That is the most the engine
// fills per lock hold on the audio goroutine. One chunk is 23 ms of audio at 44.1 kHz. The cases
// are:
//   - unity, which skips the multiply.
//   - a steady gain.
//   - a ramp that steps every frame.
func BenchmarkGain(b *testing.B) {
	// cases lists each state of the gain stage.
	cases := []struct {
		// name names the case.
		name string
		// start returns the gain stage at the start of each chunk.
		start func() level
	}{
		{name: "unity", start: func() level { return level{gain: 1, target: 1, step: 0, left: 0} }},
		{name: "steady", start: func() level { return level{gain: 0.44, target: 0.44, step: 0, left: 0} }},
		{
			name: "ramp",
			start: func() level {
				lvl := level{gain: 1, target: 1, step: 0, left: 0}
				lvl.rampTo(0.44, 2*chunkFrames)

				return lvl
			},
		},
	}

	for _, tc := range cases {
		b.Run(tc.name, func(b *testing.B) {
			frames := constFrames(chunkFrames, 0.5)

			b.SetBytes(chunkFrames * bytesPerFrame)

			for b.Loop() {
				lvl := tc.start()
				lvl.apply(frames)
			}
		})
	}
}

// BenchmarkEngineStreamGain measures the engine filling a device read of 4,096 frames from a
// track at a steady gain. It compares that with the same track at unity, so the gain stage's
// share of the audio goroutine's work shows.
func BenchmarkEngineStreamGain(b *testing.B) {
	for _, tc := range []struct {
		// name names the case.
		name string
		// gain is the track's gain.
		gain float64
	}{{name: "unity", gain: 1}, {name: "steady", gain: 0.44}} {
		b.Run(tc.name, func(b *testing.B) {
			track, _ := seqTrack(1, 1<<30, output.DefaultSampleRate)
			track.level.set(tc.gain)

			e := newEngine(output.DefaultSampleRate)
			e.EnqueueAt(track, 0)

			dst := make([][2]float64, 4*chunkFrames)

			b.SetBytes(int64(len(dst)) * bytesPerFrame)

			for b.Loop() {
				e.Stream(dst)
			}
		})
	}
}

// BenchmarkResample measures the resampler the engine puts before a track whose rate differs
// from the output's. Each case fills one device read of 4,096 frames. The cases resample down
// from high resolution rates and up from CD audio.
func BenchmarkResample(b *testing.B) {
	for _, rates := range [][2]beep.SampleRate{
		{48_000, 44_100},
		{96_000, 44_100},
		{192_000, 44_100},
		{192_000, 96_000},
		{44_100, 96_000},
		{44_100, 192_000},
	} {
		from, to := rates[0], rates[1]

		b.Run(fmt.Sprintf("from=%d/to=%d", from, to), func(b *testing.B) {
			track, _ := seqTrack(1, 1<<40, int(from))
			resampled := resample.New(from, to, track.dec.Stream)
			samples := make([][2]float64, 4096)

			b.SetBytes(int64(len(samples)) * bytesPerFrame)
			b.ReportAllocs()

			for b.Loop() {
				n, ok := resampled.Stream(samples)
				require.True(b, ok)
				require.Len(b, samples[:n], len(samples))
			}
		})
	}
}
