// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package audio

import (
	"bufio"
	"fmt"
	"testing"

	"github.com/gopxl/beep/v2"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/internal/audio/decode"
	"github.com/nicholas-fedor/gofi/internal/audio/output"
	"github.com/nicholas-fedor/gofi/internal/audio/resample"
)

// bytesPerFrame is the size of one interleaved float32 stereo frame, as a device takes it, which
// the benchmarks report their throughput in.
const bytesPerFrame = decode.Channels * 4

// BenchmarkGain measures the gain stage on one chunk of 1,024 frames, the most the engine fills
// per lock hold on the audio goroutine: unity, which skips the multiply, a steady gain, and a
// ramp that steps every frame. One chunk is 23 ms of audio at 44.1 kHz.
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
// track at a steady gain, against the same track at unity, so the gain stage's share of the
// audio goroutine's work shows.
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

			e := NewEngine(output.DefaultSampleRate)
			e.Enqueue(track)

			dst := make([][2]float64, 4*chunkFrames)

			b.SetBytes(int64(len(dst)) * bytesPerFrame)

			for b.Loop() {
				e.Stream(dst)
			}
		})
	}
}

// endless reads the same bytes over and over, never ending.
type endless struct {
	// data is the bytes.
	data []byte
	// at is where the next read starts in data.
	at int
}

// Read fills p from data, starting over at its end.
//
// Parameters:
//   - p: where the bytes go.
//
// Returns:
//   - int: len(p).
//   - error: nil.
func (e *endless) Read(p []byte) (int, error) {
	for n := 0; n < len(p); {
		copied := copy(p[n:], e.data[e.at:])
		n += copied
		e.at = (e.at + copied) % len(e.data)
	}

	return len(p), nil
}

// BenchmarkFFmpegStream measures turning ffmpeg's output into frames, one device read of 4,096
// frames at a time, as every AAC, Opus and ALAC track plays. The output comes from memory, so
// only gofi's share of the work shows.
func BenchmarkFFmpegStream(b *testing.B) {
	pcm := make([]byte, 64<<10)
	for i := range pcm {
		pcm[i] = byte(i * 7)
	}

	stream := &ffmpegStream{proc: &ffmpegProcess{out: bufio.NewReader(&endless{data: pcm, at: 0})}}
	samples := make([][2]float64, 4096)

	b.SetBytes(int64(len(samples)) * frameBytes)
	b.ReportAllocs()

	for b.Loop() {
		n, ok := stream.Stream(samples)
		require.True(b, ok)
		require.Len(b, samples[:n], len(samples))
	}
}

// BenchmarkResample measures the resampler the engine puts before a track whose rate differs
// from the output's, filling one device read of 4,096 frames: down from high resolution rates,
// and up from CD audio.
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
