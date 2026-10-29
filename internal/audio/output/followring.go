// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package output

import (
	"sync"
)

// frameRing holds the frames a [Following] pulled from its source and the device has not
// taken yet, as interleaved float32 samples. The pump writes to it and the device's goroutine
// reads from it. Each does so under the ring's own lock, which neither holds for long.
type frameRing struct {
	// samples is the ring's store, two samples a frame.
	samples []float32
	// mu guards the fields below and the samples they cover.
	mu sync.Mutex
	// head is the first frame held.
	head int
	// size is how many frames are held.
	size int
	// limit is the most frames held, which the store holds at any rate.
	limit int
}

// newFrameRing returns an empty ring that can hold up to capacity frames.
//
// Parameters:
//   - capacity: the most frames the ring holds at any rate.
//
// Returns:
//   - *frameRing: the ring, which holds up to capacity frames until reset says otherwise.
func newFrameRing(capacity int) *frameRing {
	return &frameRing{samples: make([]float32, channels*capacity), mu: sync.Mutex{}, head: 0, size: 0, limit: capacity}
}

// len returns how many frames the ring holds.
//
// Returns:
//   - int: the frames.
func (r *frameRing) len() int {
	r.mu.Lock()
	defer r.mu.Unlock()

	return r.size
}

// read moves frames from the ring into dst, as many as dst holds or the ring has.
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

// reset empties the ring and sets how many frames it holds from now on, which the store's
// capacity bounds.
//
// Parameters:
//   - limit: the most frames to hold.
func (r *frameRing) reset(limit int) {
	r.mu.Lock()
	defer r.mu.Unlock()

	r.head, r.size, r.limit = 0, 0, min(limit, len(r.samples)/channels)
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
