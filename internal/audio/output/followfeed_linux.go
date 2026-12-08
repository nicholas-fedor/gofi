// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

//go:build linux

package output

import (
	"math"
	"sync"
)

// newFill returns the callback that gives a device stream its frames.
//
// It hands over the ring's frames at the volume it ramps to. While the sink is paused or the ring
// runs dry, it hands over silence. Each stream's callback has a gain of its own, so the end of an
// old stream's last read never races the new stream's first.
//
// Returns:
//   - func([]float32): the callback.
func (f *feed) newFill() func(samples []float32) {
	gain := math.Float64frombits(f.volume.Load())

	return func(samples []float32) {
		if !f.playing.Load() {
			clear(samples)

			return
		}

		frames := f.ring.read(samples)
		clear(samples[channels*frames:])

		gain = rampGain(samples, gain, math.Float64frombits(f.volume.Load()))

		f.poke()
	}
}

// rampGain scales interleaved samples from one gain to another, changing a little each frame
// so a change of volume makes no click.
//
// Parameters:
//   - samples: the samples, two a frame.
//   - from: the gain the last read ended at.
//   - to: the gain to ramp to.
//
// Returns:
//   - float64: the gain the samples end at, which is to.
func rampGain(samples []float32, from, to float64) float64 {
	frames := len(samples) / channels

	for i := range frames {
		gain := to
		if from != to {
			gain = from + (to-from)*float64(i+1)/float64(frames)
		}

		samples[channels*i] *= float32(gain)
		samples[channels*i+1] *= float32(gain)
	}

	return to
}

// newFrameRing returns an empty ring with a capacity in frames.
//
// Parameters:
//   - capacity: the most frames the ring has room for at any rate.
//
// Returns:
//   - *frameRing: the ring, which takes that many frames until a reset sets another limit.
func newFrameRing(capacity int) *frameRing {
	return &frameRing{samples: make([]float32, channels*capacity), mu: sync.Mutex{}, head: 0, size: 0, limit: capacity}
}

// read moves frames from the ring into a buffer, as many as the buffer has room for or the ring
// has.
//
// Parameters:
//   - dst: where the samples go, two a frame.
//
// Returns:
//   - int: how many frames moved.
func (r *frameRing) read(dst []float32) int {
	r.mu.Lock()
	defer r.mu.Unlock()

	frames := min(len(dst)/channels, r.size)
	capacity := len(r.samples) / channels

	for i := range frames {
		at := (r.head + i) % capacity

		dst[channels*i], dst[channels*i+1] = r.samples[channels*at], r.samples[channels*at+1]
	}

	r.head = (r.head + frames) % capacity

	r.size -= frames

	return frames
}

// room returns how many more frames the ring holds before it is full.
//
// Returns:
//   - int: the frames.
func (r *frameRing) room() int {
	r.mu.Lock()
	defer r.mu.Unlock()

	return r.limit - r.size
}

// write adds frames to the ring, as many as it has room for.
//
// Parameters:
//   - frames: the frames.
//
// Returns:
//   - int: how many frames were added.
func (r *frameRing) write(frames [][2]float64) int {
	r.mu.Lock()
	defer r.mu.Unlock()

	count := min(len(frames), r.limit-r.size)
	capacity := len(r.samples) / channels

	for i, frame := range frames[:count] {
		at := (r.head + r.size + i) % capacity

		r.samples[channels*at], r.samples[channels*at+1] = float32(frame[0]), float32(frame[1])
	}

	r.size += count

	return count
}
