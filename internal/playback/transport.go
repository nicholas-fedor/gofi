// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package playback

import (
	"context"
	"math"
	"time"
)

// restartThreshold is how far into a track Prev restarts it instead of going back.
const restartThreshold = 3 * time.Second

// Add appends items to the queue.
func (c *Controller) Add(ctx context.Context, items []Item) error {
	return c.do(ctx, func(ctx context.Context) error {
		c.queue.add(items)
		c.syncNext(ctx)

		return nil
	})
}

// Jump plays the queue entry with id without changing the queue, where its item resumes.
func (c *Controller) Jump(ctx context.Context, id uint64) error {
	return c.do(ctx, func(ctx context.Context) error {
		return c.startPlaying(ctx, id, atResume)
	})
}

// Next plays the following entry where its item resumes, passing over the entries known to be
// unavailable, or stops at the end of the queue.
func (c *Controller) Next(ctx context.Context) error {
	return c.do(ctx, func(ctx context.Context) error {
		next := c.playable(c.queue.following(c.state.Current, c.state.Repeat, false), 0)
		if next == 0 {
			c.stopPlayback()

			return nil
		}

		return c.startPlaying(ctx, next, atResume)
	})
}

// Pause pauses output.
func (c *Controller) Pause(ctx context.Context) error {
	return c.do(ctx, func(context.Context) error {
		if c.state.Status == StatusPlaying {
			c.sink.Pause()

			c.state.Status = StatusPaused
		}

		return nil
	})
}

// Play replaces the queue with items and plays the item at start where it resumes.
func (c *Controller) Play(ctx context.Context, items []Item, start int) error {
	return c.do(ctx, func(ctx context.Context) error {
		id := c.queue.replace(items, start)
		c.forgetFailures()

		if id == 0 {
			c.stopPlayback()

			return ErrNotFound
		}

		return c.startPlaying(ctx, id, atResume)
	})
}

// Prev restarts the current entry from its start when past the first few seconds. Otherwise it
// plays the preceding entry where its item resumes.
func (c *Controller) Prev(ctx context.Context) error {
	return c.do(ctx, func(ctx context.Context) error {
		prev := c.queue.preceding(c.state.Current, c.state.Repeat)
		if c.state.Position > restartThreshold || prev == 0 {
			if c.state.Current == 0 {
				return ErrNothingPlaying
			}

			return c.seekHeard(ctx, 0, nil)
		}

		return c.startPlaying(ctx, prev, atResume)
	})
}

// Remove deletes the queue entry with id. Removing the current entry plays the one after it,
// where its item resumes, or stops and clears the state's error when none follows.
func (c *Controller) Remove(ctx context.Context, id uint64) error {
	return c.do(ctx, func(ctx context.Context) error {
		if id != c.state.Current {
			if !c.queue.remove(id) {
				return ErrNotFound
			}

			c.syncNext(ctx)

			return nil
		}

		next := c.queue.following(id, c.state.Repeat, false)
		c.queue.remove(id)

		if next == 0 || next == id {
			c.stopPlayback()

			c.ended = nil
			c.state.Err = nil
			c.state.Current = 0

			return nil
		}

		if c.state.Status == StatusPaused {
			return c.startPaused(ctx, next, atResume)
		}

		return c.startPlaying(ctx, next, atResume)
	})
}

// Restore replaces playback with saved state, stopped, and clears the state's error. Resume then
// continues the current entry from the saved position, or where its item resumes when the saved
// position is its start, as it is after a stop.
func (c *Controller) Restore(ctx context.Context, saved *Saved) error {
	return c.do(ctx, func(context.Context) error {
		c.stopPlayback()

		ids := c.queue.restore(saved.Items, saved.Order, saved.Shuffle)
		c.forgetFailures()

		c.ended = nil
		c.state.Err = nil
		c.state.Current = 0
		c.state.Position = 0
		c.resumeAt = atResume

		if saved.Current >= 0 && saved.Current < len(ids) {
			c.state.Current = ids[saved.Current]
			c.state.Position = max(saved.Position, 0)
		}

		if c.state.Position > 0 {
			c.resumeAt = c.state.Position
		}

		c.state.Volume = volumeOr(saved.Volume, 1)
		c.sink.SetVolume(c.state.Volume)

		c.state.Repeat = saved.Repeat

		return nil
	})
}

// Resume resumes output. When stopped, it starts the current entry, or the first one.
func (c *Controller) Resume(ctx context.Context) error {
	return c.do(ctx, c.resumePlayback)
}

// Seek moves the current entry to pos. A track that cannot seek in place, such as a song a
// media server streams, reopens at pos while it keeps playing, and the call returns once the
// reopened track plays, or once a later seek replaces this one.
func (c *Controller) Seek(ctx context.Context, pos time.Duration) error {
	reply := make(chan error, 1)
	cmd := command{
		fn:       func(ctx context.Context) error { return c.seekHeard(ctx, max(pos, 0), reply) },
		reply:    reply,
		readOnly: false,
	}

	return c.send(ctx, cmd)
}

// SetRepeat sets the repeat mode.
func (c *Controller) SetRepeat(ctx context.Context, mode Repeat) error {
	return c.do(ctx, func(ctx context.Context) error {
		c.state.Repeat = mode
		c.syncNext(ctx)

		return nil
	})
}

// SetShuffle turns shuffle mode on or off. Turning it on shuffles the queue with the current
// entry first, and turning it off returns the queue to the order it was added in. The current
// entry keeps playing. Setting the mode that is already set leaves the queue as it is.
func (c *Controller) SetShuffle(ctx context.Context, on bool) error {
	return c.do(ctx, func(ctx context.Context) error {
		c.queue.setShuffle(on, c.state.Current)
		c.syncNext(ctx)

		return nil
	})
}

// SetVolume sets the output gain, clamped to the range 0 to 1. A volume that is not a number,
// such as one sent over D-Bus, leaves the gain as it is.
func (c *Controller) SetVolume(ctx context.Context, volume float64) error {
	return c.do(ctx, func(context.Context) error {
		c.state.Volume = volumeOr(volume, c.state.Volume)
		c.sink.SetVolume(c.state.Volume)

		return nil
	})
}

// SetStreamTitle records what a live stream says is on air. The title shows in the state while
// the stream's entry is current. It is keyed by the stream rather than the entry, because a
// stream opened ahead of time for gapless playback reports titles before its entry is current.
// Each stream keeps its own title, so the next entry's stream does not hide the current one's.
// Titles of streams no queue entry plays are dropped.
//
// Parameters:
//   - ctx: bounds the call.
//   - source: the item's source, such as radio.
//   - ref: the item's reference within its source.
//   - title: the title, such as "Artist - Song".
//
// Returns:
//   - error: the controller has stopped or ctx ended.
func (c *Controller) SetStreamTitle(ctx context.Context, source, ref, title string) error {
	return c.do(ctx, func(context.Context) error {
		c.titles[streamKey(source, ref)] = title
		c.dropUnqueued()

		return nil
	})
}

// Stop stops output and releases the current track. The queue is kept.
func (c *Controller) Stop(ctx context.Context) error {
	return c.do(ctx, func(context.Context) error {
		c.stopPlayback()

		return nil
	})
}

// Toggle pauses when playing and resumes otherwise.
func (c *Controller) Toggle(ctx context.Context) error {
	return c.do(ctx, func(ctx context.Context) error {
		if c.state.Status == StatusPlaying {
			c.sink.Pause()

			c.state.Status = StatusPaused

			return nil
		}

		return c.resumePlayback(ctx)
	})
}

// streamKey names a stream by its item's source and reference.
func streamKey(source, ref string) string {
	return source + "\x00" + ref
}

// volumeOr clamps a volume to the range 0 to 1. The built-in min and max pass NaN through, so
// NaN gives fallback instead.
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
