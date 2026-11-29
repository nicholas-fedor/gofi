// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package playback

import (
	"context"
	"math"
	"time"

	"github.com/nicholas-fedor/gofi/internal/playback/open"
	"github.com/nicholas-fedor/gofi/internal/playback/queue"
	"github.com/nicholas-fedor/gofi/internal/playback/replaygain"
)

// Transport is the transport part of the controller, as the commands and the desktop's media
// controls drive it.
type Transport interface {
	// Toggle pauses when playing and resumes otherwise.
	Toggle(ctx context.Context) error
	// Pause pauses output.
	Pause(ctx context.Context) error
	// Resume resumes output, or starts the current entry when stopped.
	Resume(ctx context.Context) error
	// Stop stops output and keeps the queue.
	Stop(ctx context.Context) error
	// Next plays the following entry.
	Next(ctx context.Context) error
	// Prev restarts the current entry or plays the preceding one.
	Prev(ctx context.Context) error
	// Seek moves the current entry to pos.
	Seek(ctx context.Context, pos time.Duration) error
	// SetVolume sets the output gain from 0 to 1.
	SetVolume(ctx context.Context, volume float64) error
	// SetRepeat sets the repeat mode.
	SetRepeat(ctx context.Context, mode queue.Repeat) error
	// SetShuffle turns shuffle mode on or off.
	SetShuffle(ctx context.Context, on bool) error
}

// restartThreshold is how far into a track Prev restarts it instead of going back.
const restartThreshold = 3 * time.Second

// The playback controller applies the settings the ReplayGain watch reads, and takes the
// transport commands.
var (
	_ replaygain.Player = (*Controller)(nil)
	_ Transport         = (*Controller)(nil)
)

// Clear removes every queue entry except the current one, which is left as it is, whether
// playing, paused or stopped. That clears both the played entries and the ones up next. With no
// current entry, the queue is emptied.
//
// Parameters:
//   - ctx: bounds the call.
//
// Returns:
//   - error: the controller has stopped or ctx ended.
func (c *Controller) Clear(ctx context.Context) error {
	return c.do(ctx, func(ctx context.Context) error {
		c.queue.Keep(c.state.Current)
		c.syncNext(ctx)

		return nil
	})
}

// Move moves the queue entry with id by offset places in the play order, as [State.Queue]
// lists it. A negative offset moves it toward the start, and the entry stops at either end.
// Any entry can move, the current one included. Playback is left as it is. With shuffle on, the
// entry moves within the shuffled order. Turning shuffle off then returns the queue to the order
// it was added in.
//
// Parameters:
//   - ctx: bounds the call.
//   - id: the entry to move.
//   - offset: how many places to move it, negative to move it up.
//
// Returns:
//   - error: [ErrNotFound] for an unknown entry, or the controller has stopped or ctx ended.
func (c *Controller) Move(ctx context.Context, id uint64, offset int) error {
	return c.do(ctx, func(ctx context.Context) error {
		if !c.queue.Move(id, offset) {
			return ErrNotFound
		}

		c.syncNext(ctx)

		return nil
	})
}

// RemoveSource removes the queue entries of the source with key, such as a source the user
// removed, in one command. The current entry goes last, so when it is the source's, the entry
// of another source after it plays where its item resumes, paused when playback is paused. When
// none follows, playback stops and the state's error is cleared.
//
// Parameters:
//   - ctx: bounds the call.
//   - key: the source's key.
//
// Returns:
//   - error: the controller has stopped or ctx ended.
func (c *Controller) RemoveSource(ctx context.Context, key string) error {
	return c.do(ctx, func(ctx context.Context) error {
		current, playing := c.queue.Entry(c.state.Current)

		c.queue.RemoveSource(key, c.state.Current)

		if playing && current.Item.Source == key {
			return c.removeCurrent(ctx)
		}

		c.syncNext(ctx)

		return nil
	})
}

// Reshuffle shuffles the entries up next once. The played entries and the current one keep
// their places, and the shuffle mode stays as it is. With no current entry, every entry is
// shuffled.
//
// Parameters:
//   - ctx: bounds the call.
//
// Returns:
//   - error: the controller has stopped or ctx ended.
func (c *Controller) Reshuffle(ctx context.Context) error {
	return c.do(ctx, func(ctx context.Context) error {
		c.queue.ShuffleAfter(c.state.Current)
		c.syncNext(ctx)

		return nil
	})
}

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

// Add appends items to the queue.
func (c *Controller) Add(ctx context.Context, items []queue.Item) error {
	return c.do(ctx, func(ctx context.Context) error {
		c.queue.Add(items)
		c.syncNext(ctx)

		return nil
	})
}

// Jump plays the queue entry with id without changing the queue, where its item resumes.
func (c *Controller) Jump(ctx context.Context, id uint64) error {
	return c.do(ctx, func(ctx context.Context) error {
		return c.begin(ctx, id, open.AtResume, StatusPlaying)
	})
}

// Next plays the following entry where its item resumes, passing over the entries known to be
// unavailable, or stops at the end of the queue.
func (c *Controller) Next(ctx context.Context) error {
	return c.do(ctx, func(ctx context.Context) error {
		next := c.playable(c.queue.Following(c.state.Current, c.state.Repeat, false), 0)
		if next == 0 {
			c.stopPlayback()

			return nil
		}

		return c.begin(ctx, next, open.AtResume, StatusPlaying)
	})
}

// Pause pauses output. A live stream's connection ends, and Resume connects again.
func (c *Controller) Pause(ctx context.Context) error {
	return c.do(ctx, c.pausePlayback)
}

// Play replaces the queue with items and plays the item at start where it resumes.
func (c *Controller) Play(ctx context.Context, items []queue.Item, start int) error {
	return c.do(ctx, func(ctx context.Context) error {
		id := c.queue.Replace(items, start)
		c.forgetFailures()

		if id == 0 {
			c.stopPlayback()

			return ErrNotFound
		}

		return c.begin(ctx, id, open.AtResume, StatusPlaying)
	})
}

// Prev restarts the current entry from its start when it is more than 3 seconds in, or when no
// entry precedes it. Otherwise it plays the preceding entry where its item resumes.
func (c *Controller) Prev(ctx context.Context) error {
	return c.do(ctx, func(ctx context.Context) error {
		prev := c.queue.Preceding(c.state.Current, c.state.Repeat)
		if c.state.Position > restartThreshold || prev == 0 {
			if c.state.Current == 0 {
				return queue.ErrNothingPlaying
			}

			return c.countedSeek(ctx, 0, nil)
		}

		return c.begin(ctx, prev, open.AtResume, StatusPlaying)
	})
}

// Remove deletes the queue entry with id. Removing the current entry plays the one after it
// where its item resumes. When none follows, it stops and clears the state's error.
func (c *Controller) Remove(ctx context.Context, id uint64) error {
	return c.do(ctx, func(ctx context.Context) error {
		if id == c.state.Current {
			return c.removeCurrent(ctx)
		}

		if !c.queue.Remove(id) {
			return ErrNotFound
		}

		c.syncNext(ctx)

		return nil
	})
}

// Restore replaces playback with saved state, stopped, and clears the state's error. Resume then
// continues the current entry from the saved position, or where its item resumes when the saved
// position is its start, as it is after a stop.
func (c *Controller) Restore(ctx context.Context, saved *queue.Saved) error {
	return c.do(ctx, func(context.Context) error {
		c.stopPlayback()

		ids := c.queue.Restore(saved.Items, saved.Order, saved.Shuffle)
		c.forgetFailures()

		c.ended = nil
		c.state.Err = nil
		c.state.Current = 0
		c.state.Position = 0
		c.resumeAt = open.AtResume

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

// Resume resumes output. When stopped, it starts the current entry, or the first one. A paused
// live stream connects again, so it plays what is on air now.
func (c *Controller) Resume(ctx context.Context) error {
	return c.do(ctx, c.resumePlayback)
}

// Seek moves the current entry to pos. A track that cannot seek in place, such as a song a
// media server streams, reopens at pos while it keeps playing. The call then returns once the
// reopened track plays, or once a later seek replaces this one.
func (c *Controller) Seek(ctx context.Context, pos time.Duration) error {
	reply := make(chan error, 1)
	cmd := command{
		fn:       func(ctx context.Context) error { return c.countedSeek(ctx, max(pos, 0), reply) },
		reply:    reply,
		readOnly: false,
	}

	return c.send(ctx, cmd)
}

// SetRepeat sets the repeat mode.
func (c *Controller) SetRepeat(ctx context.Context, mode queue.Repeat) error {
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
		c.queue.SetShuffle(on, c.state.Current)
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
			return c.pausePlayback(ctx)
		}

		return c.resumePlayback(ctx)
	})
}

// removeCurrent removes the current entry and plays the one after it where its item resumes,
// paused when playback is paused. When none follows, it stops and clears the state's error.
//
// Parameters:
//   - ctx: bounds the open of the entry that follows.
//
// Returns:
//   - error: the open failure.
func (c *Controller) removeCurrent(ctx context.Context) error {
	id := c.state.Current
	next := c.queue.Following(id, c.state.Repeat, false)
	c.queue.Remove(id)

	if next == 0 || next == id {
		c.stopPlayback()

		c.ended = nil
		c.state.Err = nil
		c.state.Current = 0

		return nil
	}

	if c.state.Status == StatusPaused {
		return c.begin(ctx, next, open.AtResume, StatusPaused)
	}

	return c.begin(ctx, next, open.AtResume, StatusPlaying)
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
