// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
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

// Add appends items to the queue.
func (c *Controller) Add(ctx context.Context, items []Item) error {
	return c.do(ctx, func(ctx context.Context) error {
		c.queue.add(items)
		c.syncNext(ctx)

		return nil
	})
}

// Jump plays the queue entry with id without changing the queue.
func (c *Controller) Jump(ctx context.Context, id uint64) error {
	return c.do(ctx, func(ctx context.Context) error {
		return c.startPlaying(ctx, id, 0)
	})
}

// Next plays the following entry, or stops at the end of the queue.
func (c *Controller) Next(ctx context.Context) error {
	return c.do(ctx, func(ctx context.Context) error {
		next := c.queue.following(c.state.Current, c.state.Repeat, false)
		if next == 0 {
			c.stopPlayback()

			return nil
		}

		return c.startPlaying(ctx, next, 0)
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

// Play replaces the queue with items and plays the item at start.
func (c *Controller) Play(ctx context.Context, items []Item, start int) error {
	return c.do(ctx, func(ctx context.Context) error {
		id := c.queue.replace(items, start)
		if id == 0 {
			c.stopPlayback()

			return ErrNotFound
		}

		return c.startPlaying(ctx, id, 0)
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

			return c.seekHeard(ctx, 0)
		}

		return c.startPlaying(ctx, prev, 0)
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
			c.stopPlayback()

			c.state.Current = 0

			return nil
		}

		if c.state.Status == StatusPaused {
			return c.startPaused(ctx, next, 0)
		}

		return c.startPlaying(ctx, next, 0)
	})
}

// Restore replaces playback with saved state, stopped. Resume then continues the current entry
// from the saved position.
func (c *Controller) Restore(ctx context.Context, saved *Saved) error {
	return c.do(ctx, func(context.Context) error {
		c.stopPlayback()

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

// Resume resumes output. When stopped, it starts the current entry, or the first one.
func (c *Controller) Resume(ctx context.Context) error {
	return c.do(ctx, c.resumePlayback)
}

// Seek moves the current entry to pos.
func (c *Controller) Seek(ctx context.Context, pos time.Duration) error {
	return c.do(ctx, func(ctx context.Context) error {
		return c.seekHeard(ctx, max(pos, 0))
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

// SetVolume sets the output gain, clamped to the range 0 to 1.
func (c *Controller) SetVolume(ctx context.Context, volume float64) error {
	return c.do(ctx, func(context.Context) error {
		c.state.Volume = min(max(volume, 0), 1)
		c.sink.SetVolume(c.state.Volume)

		return nil
	})
}

// SetStreamTitle records what a live stream says is on air. The title shows in the state while
// the stream's entry is current. It is keyed by the stream rather than the entry, because a
// stream opened ahead of time for gapless playback reports titles before its entry is current.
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
		c.liveKey, c.liveTitle = streamKey(source, ref), title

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

// follow updates the current entry and position from what is being heard.
func (c *Controller) follow(pos audio.Position) {
	switch {
	case pos.Track != nil:
		c.state.Current = c.loaded[pos.Track]
		c.state.Position = pos.Elapsed
		c.state.Duration = c.length(c.state.Current, pos.Track)
		c.state.Gain = c.applied[pos.Track].gain
	case c.state.Status == StatusPlaying:
		if cur, _ := c.engine.Tracks(); cur == nil {
			// The queue ran out and its last audio has been heard. Resume starts over.
			c.stopPlayback()

			c.state.Current = 0
		}
	default:
	}
}

// load opens entry id at offset and makes it the only loaded track. The caller sets the
// transport status.
func (c *Controller) load(ctx context.Context, id uint64, offset time.Duration) error {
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
	c.state.Duration = c.length(id, track)
	c.state.Gain = c.applied[track].gain

	return nil
}

// length returns how long entry id plays: the decoded length, or the length its metadata gives
// when the stream does not say, as with many remote MP3 streams.
func (c *Controller) length(id uint64, track *audio.Track) time.Duration {
	decoded := track.Decoded().Duration()
	if decoded > 0 {
		return decoded
	}

	entry, ok := c.queue.entry(id)
	if !ok {
		return 0
	}

	return entry.Item.Duration
}

// open opens entry id and seeks it to offset.
func (c *Controller) open(ctx context.Context, id uint64, offset time.Duration) (*audio.Track, error) {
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

	gain := c.gainFor(id)
	track := audio.NewTrack(dec, gain.Multiplier())

	c.loaded[track] = id
	c.applied[track] = trackGain{gain: gain, settings: c.gain}

	return track, nil
}

// pruneRetired forgets retired tracks other than heard. Retired tracks stay mapped while their
// buffered tail can still be heard.
func (c *Controller) pruneRetired(heard *audio.Track) {
	for track := range c.retired {
		if track != heard {
			delete(c.retired, track)
			delete(c.loaded, track)
			delete(c.applied, track)
		}
	}
}

// refresh updates the state from the engine and sink. It reports whether anything changed.
func (c *Controller) refresh() bool {
	before := c.state

	err := c.sink.Err()
	if err != nil && c.state.Status != StatusStopped {
		c.stopPlayback()

		c.state.Err = err
	}

	pos := c.engine.Position(c.sink.Buffered())

	c.follow(pos)
	c.pruneRetired(pos.Track)

	return c.state.Current != before.Current || c.state.Position != before.Position ||
		c.state.Status != before.Status || c.state.Gain != before.Gain || !errors.Is(c.state.Err, before.Err)
}

// resumePlayback implements Resume on the controller goroutine.
func (c *Controller) resumePlayback(ctx context.Context) error {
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

		return c.startPlaying(ctx, id, offset)
	default:
		return nil
	}
}

// seekHeard moves the track being heard to pos.
func (c *Controller) seekHeard(ctx context.Context, pos time.Duration) error {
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
		if c.state.Status == StatusPlaying {
			return c.startPlaying(ctx, c.loaded[heard], pos)
		}

		return c.startPaused(ctx, c.loaded[heard], pos)
	default:
		return fmt.Errorf("seek: %w", err)
	}
}

// startPaused opens entry id at offset, makes it the only loaded track, and leaves output
// paused.
func (c *Controller) startPaused(ctx context.Context, id uint64, offset time.Duration) error {
	err := c.load(ctx, id, offset)
	if err != nil {
		return err
	}

	c.sink.Pause()

	c.state.Status = StatusPaused

	c.syncNext(ctx)

	return nil
}

// startPlaying opens entry id at offset, makes it the only loaded track, and plays it.
func (c *Controller) startPlaying(ctx context.Context, id uint64, offset time.Duration) error {
	err := c.load(ctx, id, offset)
	if err != nil {
		return err
	}

	c.sink.Play()

	c.state.Status = StatusPlaying

	c.syncNext(ctx)

	return nil
}

// stopPlayback unloads every track and pauses output.
func (c *Controller) stopPlayback() {
	c.sink.Pause()
	c.sink.Flush(func() { c.engine.Load(nil, 0) })
	c.collect()

	c.state.Status = StatusStopped
	c.state.Position = 0
	c.state.Gain = AppliedGain{DB: 0, Peak: 0, Source: GainNone, Limited: false}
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

// streamKey names a stream by its item's source and reference.
func streamKey(source, ref string) string {
	return source + "\x00" + ref
}
