// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package playback

import (
	"context"
	"math"

	"github.com/nicholas-fedor/gofi/internal/audio/eq"
	"github.com/nicholas-fedor/gofi/internal/playback/equalizer"
	"github.com/nicholas-fedor/gofi/internal/playback/replaygain"
)

// The playback controller applies the settings the ReplayGain and equalizer watches read.
var (
	_ replaygain.Player = (*Controller)(nil)
	_ equalizer.Player  = (*Controller)(nil)
)

// SetReplayGain changes the ReplayGain settings. The track being decoded moves to its new gain over
// a short ramp, which avoids a click. The track queued after it takes its new gain at once.
//
// Parameters:
//   - ctx: bounds the call.
//   - settings: the new settings. A preamp or fallback that is not finite counts as 0 dB.
//
// Returns:
//   - error: the controller has stopped or ctx ended.
func (c *Controller) SetReplayGain(ctx context.Context, settings replaygain.Settings) error {
	return c.do(ctx, func(context.Context) error {
		c.gains.Set(settings)

		return nil
	})
}

// SetEqualizer changes the equalizer's curve, from the next chunk of output on.
//
// Parameters:
//   - ctx: bounds the call.
//   - curve: the curve, which the controller keeps and the caller must leave unchanged, or nil to
//     turn the equalizer off.
//
// Returns:
//   - error: the controller has stopped or ctx ended.
func (c *Controller) SetEqualizer(ctx context.Context, curve *eq.Curve) error {
	return c.do(ctx, func(context.Context) error {
		c.engine.SetCurve(curve)

		return nil
	})
}

// SetMuted mutes the output, or brings it back to the volume. A mute leaves the volume as it is.
//
// Parameters:
//   - ctx: bounds the call.
//   - muted: whether to mute.
//
// Returns:
//   - error: the controller has stopped or ctx ended.
func (c *Controller) SetMuted(ctx context.Context, muted bool) error {
	return c.do(ctx, func(context.Context) error {
		c.state.Muted = muted
		c.sink.SetVolume(c.state.OutputVolume())

		return nil
	})
}

// SetVolume sets the volume, clamped to the range 0 to 1, and ends a mute. A volume that is not a
// number, such as one sent over D-Bus, leaves the volume as it is.
//
// Parameters:
//   - ctx: bounds the call.
//   - volume: the volume, from 0 to 1.
//
// Returns:
//   - error: the controller has stopped or ctx ended.
func (c *Controller) SetVolume(ctx context.Context, volume float64) error {
	return c.do(ctx, func(context.Context) error {
		c.state.Volume, c.state.Muted = volumeOr(volume, c.state.Volume), false
		c.sink.SetVolume(c.state.OutputVolume())

		return nil
	})
}

// volumeOr clamps a volume to the range 0 to 1. The built-in min and max pass NaN through, so NaN
// gives fallback instead.
//
// Parameters:
//   - volume: the volume asked for.
//   - fallback: the volume NaN gives.
//
// Returns:
//   - float64: the volume, from 0 to 1.
func volumeOr(volume, fallback float64) float64 {
	if math.IsNaN(volume) {
		return fallback
	}

	return min(max(volume, 0), 1)
}
