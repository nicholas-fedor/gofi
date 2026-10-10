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

// follow updates the current entry and position from what is being heard. While a seek waits
// for its track to reopen, the position shows the seek's target, and a seek whose track is no
// longer heard is abandoned.
func (c *Controller) follow(pos audio.Position) {
	if r := c.reopening; r != nil && pos.Track != r.heard {
		c.cancelReopen(audio.ErrNotCurrent)
	}

	c.state.Reconnecting = pos.Track != nil && pos.Track.Reconnecting()

	switch {
	case pos.Track != nil:
		c.state.Current = c.loaded[pos.Track]
		c.state.Position = pos.Elapsed
		c.state.Duration = c.length(c.state.Current, pos.Track)
		c.state.Gain = c.applied[pos.Track].gain

		if c.reopening != nil {
			c.state.Position = c.reopening.target
		}
	case c.state.Status == StatusPlaying:
		if cur, _ := c.engine.Tracks(); cur == nil {
			// The queue ran out and its last audio has been heard. Resume starts over.
			c.stopPlayback()

			c.state.Current = 0
		}
	default:
	}
}

// load opens entry id at offset and makes it the only loaded track. A seek waiting for its
// track to reopen is abandoned. The caller sets the transport status.
func (c *Controller) load(ctx context.Context, id uint64, offset time.Duration) error {
	c.cancelReopen(audio.ErrNotCurrent)

	track, start, err := c.open(ctx, id, offset)
	if err != nil {
		c.state.Err = err

		return err
	}

	c.sink.Flush(func() { c.engine.Load(track, start) })
	c.collect()

	c.resumeAt = 0
	c.state.Err = nil
	c.state.Current = id
	c.state.Position = start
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

// open opens entry id at offset. A track that cannot seek in place opens partway through when
// its source can open it there, such as a remote song resumed after a restore.
//
// Parameters:
//   - ctx: bounds the open.
//   - id: the entry.
//   - offset: where to start.
//
// Returns:
//   - *audio.Track: the track.
//   - [time.Duration]: where the track starts, which is offset unless the stream starts near it.
//   - error: [ErrNotFound], or the open failure.
func (c *Controller) open(ctx context.Context, id uint64, offset time.Duration) (*audio.Track, time.Duration, error) {
	entry, ok := c.queue.entry(id)
	if !ok {
		return nil, 0, ErrNotFound
	}

	if offset > 0 && c.reopener != nil && c.reopener.Reopens(&entry.Item) {
		dec, start, err := c.reopenAt(ctx, &entry, offset)
		if err != nil {
			return nil, 0, err
		}

		return c.newTrack(id, dec), start, nil
	}

	dec, err := c.opener.Open(ctx, &entry.Item)
	if err != nil {
		return nil, 0, fmt.Errorf("open %q: %w", entry.Item.Title, err)
	}

	if offset > 0 {
		err = seekDecoded(dec, offset)
		if err != nil {
			_ = dec.Stream.Close()

			return nil, 0, fmt.Errorf("open %q: %w", entry.Item.Title, err)
		}
	}

	return c.newTrack(id, dec), offset, nil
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
		c.state.Status != before.Status || c.state.Gain != before.Gain || !errors.Is(c.state.Err, before.Err) ||
		c.state.Reconnecting != before.Reconnecting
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

// seekHeard moves the track being heard to pos. A track that cannot seek in place reopens at
// pos on a goroutine of its own when its source can open it there.
//
// Parameters:
//   - ctx: the controller's context.
//   - pos: the position to seek to.
//   - reply: receives the result of a reopen, or nil when nobody waits for it.
//
// Returns:
//   - error: the seek failure, [errDeferred] when reply will get the result of a reopen, or
//     [audio.ErrNotSeekable].
func (c *Controller) seekHeard(ctx context.Context, pos time.Duration, reply chan error) error {
	heard := c.engine.Position(c.sink.Buffered()).Track
	if heard == nil {
		return ErrNothingPlaying
	}

	if !heard.Decoded().Seekable && c.reopener != nil {
		return c.startReopen(ctx, heard, pos, reply)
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

// stopPlayback abandons a seek waiting for its track, unloads every track and pauses output.
func (c *Controller) stopPlayback() {
	c.cancelReopen(audio.ErrNotCurrent)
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

		track, _, err := c.open(ctx, want, 0)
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
