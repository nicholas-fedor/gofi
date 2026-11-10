// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package playback

import (
	"context"

	"github.com/nicholas-fedor/gofi/internal/audio/engine"
	"github.com/nicholas-fedor/gofi/internal/playback/replaygain"
)

// The playback controller applies the settings the ReplayGain watch reads.
var _ replaygain.Player = (*Controller)(nil)

// SetReplayGain changes the ReplayGain settings. The track being decoded moves to its new gain
// over a short ramp, so the change makes no click. The track queued after it takes its new gain
// at once.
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

// syncGain brings the gain of the tracks the engine decodes in line with the settings and the
// queue, as [replaygain.Tracks.Sync] does. While the current entry opens, the state shows the
// gain it plays at once it opens, under the settings now.
func (c *Controller) syncGain() {
	if c.loading != nil {
		c.state.Gain = c.gains.For(c.queue, c.loading.entry.ID)
	}

	c.gains.Sync(c.engine, c.queue, func(track *engine.Track) uint64 { return c.loaded[track] })
}
