// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package engine

import (
	"time"

	"github.com/nicholas-fedor/gofi/internal/audio"
	"github.com/nicholas-fedor/gofi/internal/audio/eq"
)

// level is a track's gain stage, which is the factor its samples are multiplied by, which ramps to
// a new target one output frame at a time.
type level struct {
	// gain is the factor the next frame is multiplied by, before the ramp steps.
	gain float64
	// target is the factor the ramp ends at.
	target float64
	// step is how much gain changes per frame while ramping.
	step float64
	// left is how many frames of the ramp remain, or 0 when gain is steady.
	left int
}

// gainRamp is how long a change of gain takes on the track being decoded. It is long enough
// that the change makes no click and short enough to sound immediate.
const gainRamp = 50 * time.Millisecond

// SetGain changes the factor a track's samples are multiplied by, such as its ReplayGain.
//
// The track being decoded ramps to the new gain over 50 ms of output, which keeps the change from
// clicking. Any other track, such as the one queued next, takes it at once.
//
// SetGain takes the engine lock, so it never runs during a Stream chunk.
//
// Parameters:
//   - track: the track.
//   - gain: the new factor, where 1 leaves the samples as they are.
func (e *Engine) SetGain(track *Track, gain float64) {
	e.mu.Lock()
	defer e.mu.Unlock()

	if track == e.cur {
		track.level.rampTo(gain, e.rampFrames())

		return
	}

	track.level.set(gain)
}

// SetCurve changes the equalizer's curve, which the next chunk of output is filtered through. It
// takes no lock, so it never waits on the audio goroutine.
//
// Parameters:
//   - curve: the curve, which the engine keeps and the caller must leave unchanged, or nil to turn
//     the equalizer off.
func (e *Engine) SetCurve(curve *eq.Curve) {
	e.curve.Store(curve)
}

// rampFrames returns how many output frames a gain ramp takes.
//
// Returns:
//   - int: the frames in 50 ms at the output rate, and at least 1.
func (e *Engine) rampFrames() int {
	return max(audio.FrameCount(gainRamp, e.rate), 1)
}

// apply multiplies frames by the gain, stepping a running ramp once per frame. A steady gain of 1
// leaves frames untouched.
//
// Parameters:
//   - frames: the frames, changed in place.
func (l *level) apply(frames [][2]float64) {
	if l.left > 0 {
		ramped := min(l.left, len(frames))

		// When the ramp ends in frames, its last frame is left to the steady gain below, so it
		// plays at exactly the target whatever the rounding of the steps.
		stepped := ramped
		if ramped == l.left {
			stepped--
		}

		gain, step := l.gain, l.step

		for i := range frames[:stepped] {
			gain += step

			frames[i][0] *= gain
			frames[i][1] *= gain
		}

		l.gain, l.left = gain, l.left-ramped

		if l.left > 0 {
			return
		}

		l.gain = l.target
		frames = frames[stepped:]
	}

	if l.gain == 1 {
		return
	}

	gain := l.gain
	for i := range frames {
		frames[i][0] *= gain
		frames[i][1] *= gain
	}
}

// rampTo starts a ramp from the current gain to a target over a length in frames. The last frame
// of the ramp plays at exactly the target. A ramp to the current target changes nothing.
//
// Parameters:
//   - gain: the target factor.
//   - frames: the ramp length, at least 1.
func (l *level) rampTo(gain float64, frames int) {
	if gain == l.target {
		return
	}

	l.target = gain
	l.left = frames
	l.step = (gain - l.gain) / float64(frames)
}

// set changes the gain at once, ending any ramp.
//
// Parameters:
//   - gain: the factor.
func (l *level) set(gain float64) {
	l.gain, l.target, l.step, l.left = gain, gain, 0, 0
}
