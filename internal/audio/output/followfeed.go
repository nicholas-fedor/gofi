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
	// limit is the most frames held, which the store holds at any rate.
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

// newFill returns the callback a device stream asks for frames with. It hands over the ring's
// frames at the volume it ramps to. While the sink is paused or the ring runs dry, it hands over
// silence. Each stream's callback keeps its own gain, so the end of an old stream's last read
// never races the new stream's first.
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

// poke wakes the pump without waiting.
func (f *feed) poke() {
	select {
	case f.wake <- struct{}{}:
	default:
	}
}

// rampGain scales interleaved samples from one gain to another, changing a little each frame
// so a change of volume makes no click.
//
// Parameters:
//   - samples: the samples, two a frame.
//   - from: the gain the last read ended at.
//   - to: the gain to reach.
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
