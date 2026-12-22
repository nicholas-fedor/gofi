// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package playback

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/nicholas-fedor/gofi/internal/audio"
	"github.com/nicholas-fedor/gofi/internal/audio/engine"
	"github.com/nicholas-fedor/gofi/internal/playback/open"
	"github.com/nicholas-fedor/gofi/internal/playback/queue"
	"github.com/nicholas-fedor/gofi/internal/playback/replaygain"
)

// pausePlayback implements Pause on the controller goroutine.
//
// A live stream closes, and its entry is still current, paused at the position heard. Its
// connection would otherwise fill its buffers with audio that is old by the time it plays, and the
// station drops a listener that stops reading.
//
// An open of a live stream is abandoned the same way. When a track plays its last frames and the
// live stream after it already decodes, the stream becomes the paused entry and those frames are
// dropped.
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

	if ahead := c.jobs.Ahead(); ahead != nil && c.opener.Live(&ahead.Entry.Item) {
		c.jobs.CancelAhead()
	}

	id, pos := c.state.Current, c.state.Position

	if cur, _ := c.engine.Tracks(); cur != nil && c.tracks.ID(cur) != id {
		id, pos = c.tracks.ID(cur), 0
	}

	if !c.isLive(id) {
		return nil
	}

	return c.begin(ctx, id, pos, StatusPaused)
}

// resumePlayback implements Resume on the controller goroutine. An entry that is opening plays once
// it opens, and a paused live stream connects again. Once stopped, the current entry starts at the
// position a Restore gave, or where its item resumes.
//
// Parameters:
//   - ctx: the controller's context, which bounds the open and the stream it opens.
//
// Returns:
//   - error: [queue.ErrNothingPlaying] for an empty queue, or the failure to start the entry.
func (c *Controller) resumePlayback(ctx context.Context) error {
	switch c.state.Status {
	case StatusPaused:
		if c.released() {
			return c.begin(ctx, c.state.Current, open.AtResume, StatusPlaying)
		}

		if c.jobs.Loading() == nil {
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
			id, offset = c.queue.Following(0, queue.RepeatOff, false), open.AtResume
		}

		if id == 0 {
			return queue.ErrNothingPlaying
		}

		return c.begin(ctx, id, offset, StatusPlaying)
	default:
		return nil
	}
}

// countedSeek moves the track being heard to pos for a seek or a restart the listener asked for and
// counts it in the state's Seeks once it is taken.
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

// seekHeard moves the track being heard to pos.
//
// A track that cannot seek in place reopens at pos on a goroutine of its own when its source can
// open it there. While the current entry opens, the seek waits for it to open and is answered at
// once.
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
	// An entry that opens takes the seek once it opens, and shows its target meanwhile.
	loading := c.jobs.Loading()
	if loading != nil {
		loading.Seek, loading.Target = true, pos
		c.state.Position = pos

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
		// The engine already moved on to the next track, so reopen the heard one at pos. A pos of 0
		// restarts it rather than starting it where its item resumes.
		if c.state.Status == StatusPlaying {
			return c.begin(ctx, c.tracks.ID(heard), pos, StatusPlaying)
		}

		return c.begin(ctx, c.tracks.ID(heard), pos, StatusPaused)
	default:
		return fmt.Errorf("seek: %w", err)
	}
}

// stopPlayback abandons a seek waiting for its track and every open. Then it unloads every
// track and pauses output.
func (c *Controller) stopPlayback() {
	c.jobs.CancelReopen(engine.ErrNotCurrent)
	c.jobs.CancelOpens()
	c.sink.Pause()
	c.sink.Flush(func() { c.engine.Load(nil, 0) })
	c.collect()

	c.state.Status = StatusStopped
	c.state.Loading = false
	c.state.Position = 0
	c.state.Gain = replaygain.Applied{DB: 0, Peak: 0, Source: replaygain.SourceNone, Limited: false}
}

// finishReopen swaps in the track a seek reopened, at a frame boundary.
//
// The next track is still queued. A result for a seek that was replaced or abandoned is closed and
// dropped. A failed reopen leaves the track playing where it was. When the engine had moved on to
// the next track, the reopened one replaces everything, and its entry is then current again with no
// error.
//
// Parameters:
//   - ctx: bounds syncing the next track when the engine had moved on.
//   - res: what the goroutine of the reopen opened.
func (c *Controller) finishReopen(ctx context.Context, res *open.Result) {
	pending := c.jobs.TakeReopen(res)
	if pending == nil {
		return
	}

	if res.Err != nil {
		err := fmt.Errorf("seek: %w", res.Err)

		// Nobody waits for a restart's answer, so a failure other than a stream that cannot seek
		// shows in the state.
		if pending.Reply == nil && !errors.Is(res.Err, audio.ErrNotSeekable) {
			c.state.Err = err
		}

		pending.Answer(err)

		return
	}

	// The open's context bounds the stream's request, so it lives as long as the track.
	track := c.newTrack(pending.ID, res.Dec, pending.Cancel)

	var err error

	c.sink.Flush(func() { err = c.engine.Swap(pending.Heard, track, res.Start) })

	if errors.Is(err, engine.ErrNotCurrent) {
		// The engine moved on while the heard track's tail played. The reopened track then replaces
		// everything, and its entry is current again.
		c.sink.Flush(func() { c.engine.Load(track, res.Start) })

		c.ended = nil
		c.state.Err = nil
		c.state.Current = pending.ID

		c.syncNext(ctx)
	}

	c.collect()

	c.state.Position = res.Start
	c.state.Duration = c.length(pending.ID, track)

	pending.Answer(nil)
}

// startReopen starts opening the heard track at a position on a goroutine of its own.
//
// The controller goes on handling commands while the server answers. A seek already waiting is
// replaced, with its request canceled, and the track swapped in is that of the latest seek. The
// state shows the new position at once, and the next relative seek counts from it.
//
// Parameters:
//   - ctx: the controller's context, which bounds the open.
//   - heard: the track being heard.
//   - pos: the position to seek to.
//   - reply: receives the result of the seek once the track reopens, or nil when nobody waits.
//
// Returns:
//   - error: a failure that tells the command loop not to reply when reply will get the result,
//     nil when nobody waits, or [audio.ErrNotSeekable] and [ErrNotFound] at once.
func (c *Controller) startReopen(ctx context.Context, heard *engine.Track, pos time.Duration, reply chan error) error {
	id := c.tracks.ID(heard)

	entry, ok := c.queue.Entry(id)
	if !ok {
		return ErrNotFound
	}

	if !c.opener.CanOpenAt(&entry.Item) {
		return audio.ErrNotSeekable
	}

	c.jobs.StartReopen(ctx, heard, id, &entry.Item, pos, reply)

	c.state.Position = pos

	if reply == nil {
		return nil
	}

	return errDeferred
}
