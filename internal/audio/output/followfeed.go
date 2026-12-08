// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package output

import (
	"math"
	"sync"
	"sync/atomic"
)

// feed is what the device streams of a [Following] read: the frames pulled and not yet played,
// the volume and whether the sink plays.
//
// Each stream's callback reads it on the device's goroutine, and the pump fills its ring. The
// callback wakes the pump as it takes frames.
type feed struct {
	// ring holds the frames pulled and not yet played.
	ring *frameRing
	// wake wakes the pump when the device takes frames or the sink starts playing.
	wake chan struct{}
	// volume is the output gain the device ramps to, as the bits of a float64.
	volume atomic.Uint64
	// playing reports whether the device plays the ring's frames.
	playing atomic.Bool
}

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
	// limit is the most frames held, which is never more than the store has room for.
	limit int
}

// Buffered returns the frames pulled from the source and not yet taken by the device.
//
// Returns:
//   - int: the frames.
func (f *feed) Buffered() int {
	return f.ring.len()
}

// Pause stops the device playing the ring's frames, which stay for the next Play.
func (f *feed) Pause() {
	f.playing.Store(false)
}

// Play starts or resumes the device playing the ring's frames.
func (f *feed) Play() {
	f.playing.Store(true)
	f.poke()
}

// SetVolume sets the output gain the device ramps to over its next read. A gain that is not a
// positive number, such as NaN, mutes.
//
// Parameters:
//   - volume: the gain, where 1 is unity.
func (f *feed) SetVolume(volume float64) {
	if !(volume > 0) || math.IsInf(volume, 1) {
		volume = 0
	}

	f.volume.Store(math.Float64bits(volume))
}

// poke wakes the pump without waiting.
func (f *feed) poke() {
	select {
	case f.wake <- struct{}{}:
	default:
	}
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
