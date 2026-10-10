// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package audio

import (
	"testing"
)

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
			track, _ := seqTrack(1, 1<<30, DefaultSampleRate)
			track.level.set(tc.gain)

			e := NewEngine(DefaultSampleRate)
			e.Enqueue(track)

			dst := make([][2]float64, 4*chunkFrames)

			b.SetBytes(int64(len(dst)) * bytesPerFrame)

			for b.Loop() {
				e.Stream(dst)
			}
		})
	}
}
