// Copyright (c) 2026 - Nicholas Fedor <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package playback

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/nicholas-fedor/gofi/internal/audio"
)

// restartThreshold is how far into a track Prev restarts it instead of going back.
const restartThreshold = 3 * time.Second

// Play replaces the queue with items and plays the item at start.
func (c *Controller) Play(ctx context.Context, items []Item, start int) error {
	return c.do(ctx, func(ctx context.Context) error {
		id := c.queue.replace(items, start)
		if id == 0 {
			c.stop()

			return ErrNotFound
		}

		return c.start(ctx, id, 0, true)
	})
}

// Add appends items to the queue.
func (c *Controller) Add(ctx context.Context, items []Item) error {
	return c.do(ctx, func(ctx context.Context) error {
		c.queue.add(items)
		c.syncNext(ctx)

		return nil
	})
}

// Remove deletes the queue entry with id. Removing the current entry plays the one after it.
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
			c.stop()
			c.state.Current = 0

			return nil
		}

		return c.start(ctx, next, 0, c.state.Status != StatusPaused)
	})
}

// Jump plays the queue entry with id without changing the queue.
func (c *Controller) Jump(ctx context.Context, id uint64) error {
	return c.do(ctx, func(ctx context.Context) error {
		return c.start(ctx, id, 0, true)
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

// Resume resumes output. When stopped, it starts the current entry, or the first one.
func (c *Controller) Resume(ctx context.Context) error {
	return c.do(ctx, c.resume)
}

// Toggle pauses when playing and resumes otherwise.
func (c *Controller) Toggle(ctx context.Context) error {
	return c.do(ctx, func(ctx context.Context) error {
		if c.state.Status == StatusPlaying {
			c.sink.Pause()
			c.state.Status = StatusPaused

			return nil
		}

		return c.resume(ctx)
	})
}

// Stop stops output and releases the current track. The queue is kept.
func (c *Controller) Stop(ctx context.Context) error {
	return c.do(ctx, func(context.Context) error {
		c.stop()

		return nil
	})
}

// Next plays the following entry, or stops at the end of the queue.
func (c *Controller) Next(ctx context.Context) error {
	return c.do(ctx, func(ctx context.Context) error {
		next := c.queue.following(c.state.Current, c.state.Repeat, false)
		if next == 0 {
			c.stop()

			return nil
		}

		return c.start(ctx, next, 0, true)
	})
}

// Prev restarts the current entry when past the first few seconds. Otherwise it plays the
// preceding entry.
func (c *Controller) Prev(ctx context.Context) error {
	return c.do(ctx, func(ctx context.Context) error {
		prev := c.queue.preceding(c.state.Current, c.state.Repeat)
		if c.state.Position > restartThreshold || prev == 0 {
			if c.state.Current == 0 {
				return ErrNothingPlaying
			}

			return c.seek(ctx, 0)
		}

		return c.start(ctx, prev, 0, true)
	})
}

// Seek moves the current entry to pos.
func (c *Controller) Seek(ctx context.Context, pos time.Duration) error {
	return c.do(ctx, func(ctx context.Context) error {
		return c.seek(ctx, max(pos, 0))
	})
}

// SetVolume sets the output gain, clamped to the range 0 to 1.
func (c *Controller) SetVolume(ctx context.Context, volume float64) error {
	return c.do(ctx, func(context.Context) error {
		c.state.Volume = min(max(volume, 0), 1)
		c.sink.SetVolume(c.state.Volume)

		return nil
	})
}

// SetRepeat sets the repeat mode.
func (c *Controller) SetRepeat(ctx context.Context, mode Repeat) error {
	return c.do(ctx, func(ctx context.Context) error {
		c.state.Repeat = mode
		c.syncNext(ctx)

		return nil
	})
}

// SetShuffle turns shuffle on or off. The current entry keeps playing.
func (c *Controller) SetShuffle(ctx context.Context, on bool) error {
	return c.do(ctx, func(ctx context.Context) error {
		c.queue.setShuffle(on, c.state.Current)
		c.syncNext(ctx)

		return nil
	})
}

// Restore replaces playback with saved state, stopped. Resume then continues the current entry
// from the saved position.
func (c *Controller) Restore(ctx context.Context, saved *Saved) error {
	return c.do(ctx, func(context.Context) error {
		c.stop()

		ids := c.queue.restore(saved.Items, saved.Order, saved.Shuffle)

		c.state.Current = 0
		c.state.Position = 0
		c.resumeAt = 0

		if saved.Current >= 0 && saved.Current < len(ids) {
			c.state.Current = ids[saved.Current]
			c.state.Position = max(saved.Position, 0)
			c.resumeAt = c.state.Position
		}

		c.state.Volume = min(max(saved.Volume, 0), 1)
		c.sink.SetVolume(c.state.Volume)
		c.state.Repeat = saved.Repeat

		return nil
	})
}

// resume implements Resume on the controller goroutine.
func (c *Controller) resume(ctx context.Context) error {
	switch c.state.Status {
	case StatusPaused:
		c.sink.Play()
		c.state.Status = StatusPlaying

		return nil
	case StatusPlaying:
		return nil
	case StatusStopped:
		id, offset := c.state.Current, c.resumeAt
		if _, ok := c.queue.entry(id); !ok {
			id, offset = c.queue.following(0, RepeatOff, false), 0
		}

		if id == 0 {
			return ErrNothingPlaying
		}

		return c.start(ctx, id, offset, true)
	default:
		return nil
	}
}

// start opens entry id at offset and makes it the only loaded track.
func (c *Controller) start(ctx context.Context, id uint64, offset time.Duration, play bool) error {
	track, err := c.open(ctx, id, offset)
	if err != nil {
		c.state.Err = err

		return err
	}

	c.sink.Flush(func() { c.engine.Load(track, offset) })
	c.collect()

	c.resumeAt = 0
	c.state.Err = nil
	c.state.Current = id
	c.state.Position = offset
	c.state.Duration = track.Decoded().Duration()

	if play {
		c.sink.Play()
		c.state.Status = StatusPlaying
	} else {
		c.sink.Pause()
		c.state.Status = StatusPaused
	}

	c.syncNext(ctx)

	return nil
}

// stop unloads every track and pauses output.
func (c *Controller) stop() {
	c.sink.Pause()
	c.sink.Flush(func() { c.engine.Load(nil, 0) })
	c.collect()

	c.state.Status = StatusStopped
	c.state.Position = 0
}

// seek moves the track being heard to pos.
func (c *Controller) seek(ctx context.Context, pos time.Duration) error {
	heard := c.engine.Position(c.sink.Buffered()).Track
	if heard == nil {
		return ErrNothingPlaying
	}

	var err error

	c.sink.Flush(func() { err = c.engine.Seek(heard, pos) })

	switch {
	case err == nil:
		c.state.Position = pos

		return nil
	case errors.Is(err, audio.ErrNotCurrent):
		// The engine already moved on to the next track, so reopen the heard one.
		return c.start(ctx, c.loaded[heard], pos, c.state.Status == StatusPlaying)
	default:
		return fmt.Errorf("seek: %w", err)
	}
}

// open opens entry id and seeks it to offset.
func (c *Controller) open(
	ctx context.Context,
	id uint64,
	offset time.Duration,
) (*audio.Track, error) {
	entry, ok := c.queue.entry(id)
	if !ok {
		return nil, ErrNotFound
	}

	dec, err := c.opener.Open(ctx, &entry.Item)
	if err != nil {
		return nil, fmt.Errorf("open %q: %w", entry.Item.Title, err)
	}

	if offset > 0 {
		err = seekDecoded(dec, offset)
		if err != nil {
			_ = dec.Stream.Close()

			return nil, fmt.Errorf("open %q: %w", entry.Item.Title, err)
		}
	}

	track := audio.NewTrack(dec)
	c.loaded[track] = id

	return track, nil
}

// seekDecoded moves a decoder that is not yet playing to offset.
func seekDecoded(dec *audio.Decoded, offset time.Duration) error {
	if !dec.Seekable {
		return audio.ErrNotSeekable
	}

	frame := min(dec.Format.SampleRate.N(offset), dec.Frames)

	err := dec.Stream.Seek(frame)
	if err != nil {
		return fmt.Errorf("seek: %w", err)
	}

	return nil
}

// syncNext makes sure the engine has the right track queued after the one being decoded.
// Entries that fail to open are skipped.
func (c *Controller) syncNext(ctx context.Context) {
	cur, next := c.engine.Tracks()
	if cur == nil {
		return
	}

	want := c.queue.following(c.loaded[cur], c.state.Repeat, true)
	if next != nil && c.loaded[next] == want {
		return
	}

	for range len(c.queue.entries) {
		if want == 0 {
			c.engine.Enqueue(nil)
			c.collect()

			return
		}

		track, err := c.open(ctx, want, 0)
		if err == nil {
			// If the decoding track finished meanwhile, the engine starts this one at once.
			c.engine.Enqueue(track)
			c.collect()

			return
		}

		c.state.Err = err
		want = c.queue.following(want, c.state.Repeat, false)
	}
}

// collect closes tracks the engine finished with and records decode errors.
func (c *Controller) collect() {
	for _, done := range c.engine.TakeFinished() {
		if done.Err != nil {
			entry, _ := c.queue.entry(c.loaded[done.Track])
			c.state.Err = fmt.Errorf("play %q: %w", entry.Item.Title, done.Err)
		}

		// Close errors on a finished decoder leave nothing to recover.
		_ = done.Track.Close()

		c.retired[done.Track] = true
	}
}

// refresh updates the state from the engine and sink. It reports whether anything changed.
func (c *Controller) refresh() bool {
	before := c.state

	err := c.sink.Err()
	if err != nil && c.state.Status != StatusStopped {
		c.stop()
		c.state.Err = err
	}

	pos := c.engine.Position(c.sink.Buffered())

	switch {
	case pos.Track != nil:
		c.state.Current = c.loaded[pos.Track]
		c.state.Position = pos.Elapsed
		c.state.Duration = pos.Track.Decoded().Duration()
	case c.state.Status == StatusPlaying:
		if cur, _ := c.engine.Tracks(); cur == nil {
			// The queue ran out and its last audio has been heard. Resume starts over.
			c.stop()
			c.state.Current = 0
		}
	}

	// Retired tracks stay mapped while their buffered tail can still be heard.
	for track := range c.retired {
		if track != pos.Track {
			delete(c.retired, track)
			delete(c.loaded, track)
		}
	}

	return c.state.Current != before.Current || c.state.Position != before.Position ||
		c.state.Status != before.Status || !errors.Is(c.state.Err, before.Err)
}
