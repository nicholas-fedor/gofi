// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package playback

import (
	"context"
	"math"

	"github.com/nicholas-fedor/gofi/internal/audio"
)

// trackGain is the gain a loaded track plays at, and the settings it was worked out under.
type trackGain struct {
	// gain is the gain the track plays at.
	gain AppliedGain
	// settings are the ReplayGain settings the gain was worked out under.
	settings GainSettings
}

// SetReplayGain changes the ReplayGain settings. The track being decoded moves to its new gain
// over a short ramp, so the change makes no click, and the track queued after it takes its new
// gain at once.
//
// Parameters:
//   - ctx: bounds the call.
//   - settings: the new settings. A preamp or fallback that is not finite counts as 0 dB.
//
// Returns:
//   - error: the controller has stopped or ctx ended.
func (c *Controller) SetReplayGain(ctx context.Context, settings GainSettings) error {
	return c.do(ctx, func(context.Context) error {
		c.gain = settings.sanitized()

		return nil
	})
}

// gainFor works out the gain entry id plays at under the current settings and queue.
//
// Parameters:
//   - id: the entry.
//
// Returns:
//   - AppliedGain: the gain, or the fallback gain for an entry that is not queued.
func (c *Controller) gainFor(id uint64) AppliedGain {
	entry, _ := c.queue.entry(id)

	prefer := c.gain.Mode
	if prefer == GainAuto {
		prefer = GainTrack

		if c.queue.besideAlbum(id) {
			prefer = GainAlbum
		}
	}

	return c.gain.applied(&entry.Item.Gain, prefer)
}

// syncGain brings the gain of the tracks the engine decodes in line with the settings and the
// queue, which the last command or track change may have changed. The track being decoded keeps
// its level from start to end through queue edits, such as a shuffle that leaves it without its
// album beside it in auto mode, and only a change of the settings moves it, over the engine's
// ramp. The track queued next is not heard yet, so it follows the queue as well. A track whose
// entry has left the queue keeps its gain. While the current entry opens, the state shows the
// gain it plays at once it opens, under the settings now.
func (c *Controller) syncGain() {
	if c.loading != nil {
		c.state.Gain = c.gainFor(c.loading.entry.ID)
	}

	cur, next := c.engine.Tracks()

	for _, track := range []*audio.Track{cur, next} {
		if track == nil {
			continue
		}

		have := c.applied[track]
		if track == cur && have.settings == c.gain {
			continue
		}

		id := c.loaded[track]
		if _, ok := c.queue.entry(id); !ok {
			continue
		}

		want := c.gainFor(id)

		c.applied[track] = trackGain{gain: want, settings: c.gain}

		if want != have.gain {
			c.engine.SetGain(track, want.Multiplier())
		}
	}
}

// sanitized returns the settings with a preamp or fallback that is not finite set to 0 dB, so
// that no gain turns to NaN.
//
// Returns:
//   - GainSettings: the settings.
func (s *GainSettings) sanitized() GainSettings {
	out := *s

	if math.IsNaN(out.Preamp) || math.IsInf(out.Preamp, 0) {
		out.Preamp = 0
	}

	if math.IsNaN(out.Fallback) || math.IsInf(out.Fallback, 0) {
		out.Fallback = 0
	}

	return out
}

// besideAlbum reports whether the entry before or after id in the play order is on the same
// album as id, so that the queue plays the album's tracks in a row.
//
// Parameters:
//   - id: the entry.
//
// Returns:
//   - bool: whether a neighbor shares the entry's album, and false for an entry without an
//     album or one that is not queued.
func (q *queue) besideAlbum(id uint64) bool {
	pos := q.position(id)
	if pos < 0 {
		return false
	}

	key := albumKey(&q.entries[q.order[pos]].Item)
	if key == "" {
		return false
	}

	for _, near := range []int{pos - 1, pos + 1} {
		if near >= 0 && near < len(q.order) && albumKey(&q.entries[q.order[near]].Item) == key {
			return true
		}
	}

	return false
}

// albumKey names the album of an item within its source: its album ref, or else its album
// title, which is all that entries queued without an album ref have.
//
// Parameters:
//   - item: the item.
//
// Returns:
//   - string: the key, or "" for an item without an album.
func albumKey(item *Item) string {
	switch {
	case item.AlbumRef != "":
		return item.Source + "\x00ref\x00" + item.AlbumRef
	case item.Album != "":
		return item.Source + "\x00title\x00" + item.Album
	default:
		return ""
	}
}
