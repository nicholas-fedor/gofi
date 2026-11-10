// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package playback

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/nicholas-fedor/gofi/internal/audio"
	"github.com/nicholas-fedor/gofi/internal/audio/decode"
	"github.com/nicholas-fedor/gofi/internal/audio/engine"
	"github.com/nicholas-fedor/gofi/internal/playback/queue"
	"github.com/nicholas-fedor/gofi/internal/playback/replaygain"
)

// collect closes the tracks the engine finished with on a worker. It records the failures of
// streams that failed while they played. Such a failure shows in the state at once. It shows
// again once playback moves on from the entry, so the listener learns why it stopped short.
func (c *Controller) collect() {
	for _, done := range c.engine.TakeFinished() {
		if done.Err != nil {
			entry, _ := c.queue.Entry(c.loaded[done.Track])
			err := &queue.PlayError{Err: done.Err, Op: "play", Title: entry.Item.Title, ID: entry.ID}

			c.ended = append(c.ended, err)
			c.state.Err = err
		}

		cancel, ok := c.cancels[done.Track]
		if ok {
			delete(c.cancels, done.Track)
		}

		// Closing waits on an ffmpeg process or a live stream's decoder, so it runs off the
		// controller goroutine. Its open's context ends once the decoder has closed. Close errors
		// on a finished decoder leave nothing to recover.
		track := done.Track

		c.workers.Go(func() {
			_ = track.Close()

			if cancel != nil {
				cancel()
			}
		})

		c.retired[done.Track] = true
	}
}

// follow updates the current entry and position from what is being heard. While a seek waits
// for its track to reopen, the position shows the seek's target. A seek whose track is not heard
// any more is abandoned. Moving on to another entry, or running out of queue, replaces the
// state's error with the failures of what playback skipped on the way. While the current entry
// opens, nothing is heard and the state stands. Once the last decoded track has been heard while
// the entry to follow it still opens, that entry becomes current and loading.
func (c *Controller) follow(pos engine.Position) {
	if r := c.reopening; r != nil && pos.Track != r.heard {
		c.cancelReopen(engine.ErrNotCurrent)
	}

	c.state.Reconnecting = pos.Track != nil && pos.Track.Reconnecting()

	switch {
	case pos.Track != nil:
		if id := c.loaded[pos.Track]; id != c.state.Current {
			c.moved(c.state.Current, id)
		}

		c.state.Position = pos.Elapsed
		c.state.Duration = c.length(c.state.Current, pos.Track)
		c.state.Gain = c.gains.Of(pos.Track)

		if c.reopening != nil {
			c.state.Position = c.reopening.target
		}
	case c.loading != nil:
		// The current entry opens, so nothing of it plays yet.
	case c.state.Status == StatusPlaying:
		c.heardAll()
	default:
	}
}

// heardAll moves playback on once nothing is heard while it plays. It handles three cases:
//   - the decoding track's first frames may still be on their way to the device.
//   - the entry to follow the last decoded track may still open, which makes it current and
//     loading.
//   - the queue ran out, which stops playback.
func (c *Controller) heardAll() {
	cur, _ := c.engine.Tracks()

	switch {
	case cur != nil:
		// The decoding track's first frames are still on their way to the device.
	case c.ahead != nil:
		c.promote()
	default:
		// The queue ran out and its last audio has been heard. Resume starts over.
		c.stopPlayback()
		c.moved(c.state.Current, 0)
	}
}

// length returns how long entry id plays: the decoded length, or the length its metadata gives
// when the stream does not say, as with many remote MP3 streams.
func (c *Controller) length(id uint64, track *engine.Track) time.Duration {
	decoded := track.Decoded().Duration()
	if decoded > 0 {
		return decoded
	}

	entry, ok := c.queue.Entry(id)
	if !ok {
		return 0
	}

	return entry.Item.Duration
}

// pausePlayback implements Pause on the controller goroutine. A live stream's connection would
// fill its buffers with audio that is old by the time it plays, and the station drops a listener
// that stops reading. So the stream closes and its entry stays current, paused at the position
// heard. An open of a live stream is abandoned the same way. When a track plays its last frames
// and the live stream after it already decodes, the stream becomes the paused entry and those
// frames are dropped.
//
// Parameters:
//   - ctx: the controller's context.
//
// Returns:
//   - error: always nil, because the live entry it pauses is queued.
func (c *Controller) pausePlayback(ctx context.Context) error {
	if c.state.Status != StatusPlaying {
		return nil
	}

	c.sink.Pause()

	c.state.Status = StatusPaused

	if c.ahead != nil && c.opener.Live(&c.ahead.entry.Item) {
		c.cancelAhead()
	}

	id, pos := c.state.Current, c.state.Position

	if cur, _ := c.engine.Tracks(); cur != nil && c.loaded[cur] != id {
		id, pos = c.loaded[cur], 0
	}

	if !c.isLive(id) {
		return nil
	}

	return c.startPaused(ctx, id, pos)
}

// pruneRetired forgets retired tracks other than heard. Retired tracks stay mapped while their
// buffered tail can still be heard.
func (c *Controller) pruneRetired(heard *engine.Track) {
	for track := range c.retired {
		if track != heard {
			delete(c.retired, track)
			delete(c.loaded, track)
			c.gains.Forget(track)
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
		c.state.Reconnecting != before.Reconnecting || c.state.Loading != before.Loading
}

// resumePlayback implements Resume on the controller goroutine. An entry that is opening plays
// once it opens, and a paused live stream connects again. Once stopped, the current entry starts
// at the position a Restore gave, or where its item resumes.
func (c *Controller) resumePlayback(ctx context.Context) error {
	switch c.state.Status {
	case StatusPaused:
		if c.released() {
			return c.startPlaying(ctx, c.state.Current, atResume)
		}

		if c.loading == nil {
			c.sink.Play()
		}

		c.state.Status = StatusPlaying

		c.syncNext(ctx)

		return nil
	case StatusPlaying:
		return nil
	case StatusStopped:
		id, offset := c.state.Current, c.resumeAt
		if _, ok := c.queue.Entry(id); !ok {
			id, offset = c.queue.Following(0, queue.RepeatOff, false), atResume
		}

		if id == 0 {
			return queue.ErrNothingPlaying
		}

		return c.startPlaying(ctx, id, offset)
	default:
		return nil
	}
}

// countedSeek moves the track being heard to pos for a seek or a restart the listener asked
// for, as seekHeard does, and counts it in the state's Seeks once it is taken.
//
// Parameters:
//   - ctx: the controller's context.
//   - pos: the position to seek to.
//   - reply: receives the result of a reopen, or nil when nobody waits for it.
//
// Returns:
//   - error: what seekHeard returns.
func (c *Controller) countedSeek(ctx context.Context, pos time.Duration, reply chan error) error {
	err := c.seekHeard(ctx, pos, reply)
	if err == nil || errors.Is(err, errDeferred) {
		c.state.Seeks++
	}

	return err
}

// seekHeard moves the track being heard to pos. A track that cannot seek in place reopens at
// pos on a goroutine of its own when its source can open it there. While the current entry
// opens, the seek waits for it to open and is answered at once.
//
// Parameters:
//   - ctx: the controller's context.
//   - pos: the position to seek to.
//   - reply: receives the result of a reopen, or nil when nobody waits for it.
//
// Returns:
//   - error: the seek failure, [audio.ErrNotSeekable], or a failure that tells the command loop
//     not to reply when reply will get the result of a reopen.
func (c *Controller) seekHeard(ctx context.Context, pos time.Duration, reply chan error) error {
	if c.loading != nil {
		c.seekLoading(pos)

		return nil
	}

	heard := c.engine.Position(c.sink.Buffered()).Track
	if heard == nil {
		if c.released() {
			return audio.ErrNotSeekable
		}

		return queue.ErrNothingPlaying
	}

	if !heard.Decoded().Seekable {
		return c.startReopen(ctx, heard, pos, reply)
	}

	var err error

	c.sink.Flush(func() { err = c.engine.Seek(heard, pos) })

	switch {
	case err == nil:
		c.state.Position = pos

		return nil
	case errors.Is(err, engine.ErrNotCurrent):
		// The engine already moved on to the next track, so reopen the heard one at pos. A pos
		// of 0 restarts it rather than starting it where its item resumes.
		if c.state.Status == StatusPlaying {
			return c.startPlaying(ctx, c.loaded[heard], pos)
		}

		return c.startPaused(ctx, c.loaded[heard], pos)
	default:
		return fmt.Errorf("seek: %w", err)
	}
}

// stopPlayback abandons a seek waiting for its track and every open. Then it unloads every
// track and pauses output.
func (c *Controller) stopPlayback() {
	c.cancelReopen(engine.ErrNotCurrent)
	c.cancelOpens()
	c.sink.Pause()
	c.sink.Flush(func() { c.engine.Load(nil, 0) })
	c.collect()

	c.state.Status = StatusStopped
	c.state.Loading = false
	c.state.Position = 0
	c.state.Gain = replaygain.Applied{DB: 0, Peak: 0, Source: replaygain.SourceNone, Limited: false}
}

// seekDecoded moves a decoder that is not yet playing to offset.
func seekDecoded(dec *decode.Decoded, offset time.Duration) error {
	if !dec.Seekable {
		return audio.ErrNotSeekable
	}

	frame := min(audio.FrameCount(offset, int(dec.Format.SampleRate)), dec.Frames)

	err := dec.Stream.Seek(frame)
	if err != nil {
		return fmt.Errorf("seek: %w", err)
	}

	return nil
}
