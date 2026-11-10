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
	"github.com/nicholas-fedor/gofi/internal/playback/open"
)

// errDeferred is returned by a command whose reply is sent later, when work it started on
// another goroutine finishes. The command loop does not reply for it.
var errDeferred = errors.New("reply deferred")

// finishReopen swaps in the track a seek reopened, at a frame boundary, keeping the next track
// queued. A result for a seek that was replaced or abandoned is closed and dropped. A failed
// reopen leaves the track playing where it was. When the engine had moved on to the next track,
// the reopened one replaces everything. Its entry is then current again with no error.
//
// Parameters:
//   - ctx: bounds syncing the next track when the engine had moved on.
//   - res: what the reopen's goroutine opened.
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
		// The engine moved on while the heard track's tail played, so the reopened track
		// replaces everything, as a seek in a local track does. Its entry is current again.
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

// newTrack wraps a decoder for entry id at the entry's ReplayGain and records it as loaded.
//
// Parameters:
//   - id: the entry the decoder plays.
//   - dec: the decoder.
//   - cancel: ends the context the decoder's stream was opened under, which bounds the stream
//     for as long as it plays, once the track closes.
//
// Returns:
//   - *engine.Track: the track.
func (c *Controller) newTrack(id uint64, dec *decode.Decoded, cancel context.CancelFunc) *engine.Track {
	gain := c.gains.For(c.queue, id)
	track := engine.NewTrack(dec, gain.Multiplier())

	c.tracks.Add(track, id, cancel)
	c.gains.Keep(track, gain)

	// A live stream's details show in the state while its entry is current.
	if entry, ok := c.queue.Entry(id); ok && dec.Live != nil {
		c.streams.Record(&entry.Item, dec.Live.Info, c.queue)
	}

	return track
}

// startReopen starts opening the heard track at pos on a goroutine of its own, so the controller
// keeps answering while the server answers. A seek already waiting is replaced: its request is
// canceled and only the latest seek's track is swapped in. The state shows pos at once, so the
// next relative seek counts from it.
//
// Parameters:
//   - ctx: the controller's context, which bounds the open.
//   - heard: the track being heard.
//   - pos: the position to seek to.
//   - reply: receives the seek's result once the track reopens, or nil when nobody waits.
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
