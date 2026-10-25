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
)

// Reopener opens queue items partway through, for seeking in a track that cannot seek in place,
// such as a song a media server streams. An [Opener] that is also a Reopener makes such tracks
// seekable.
type Reopener interface {
	// Reopens reports whether item's source can open it partway through at all. It must answer
	// at once, without I/O.
	Reopens(item *Item) bool
	// OpenAt returns a decoder for item that starts at offset, or as near it as the stream
	// allows, with its read-ahead filled, and the position in the track it starts at. The
	// controller closes the decoder when done.
	OpenAt(ctx context.Context, item *Item, offset time.Duration) (*decode.Decoded, time.Duration, error)
}

// reopen is a seek waiting for its track to open at the new position on a goroutine of its own.
type reopen struct {
	// heard is the track the seek replaces.
	heard *audio.Track
	// cancel ends the open.
	cancel context.CancelFunc
	// reply receives the seek's result, or is nil when nobody waits for it.
	reply chan error
	// seq tells this seek's result from those of the seeks it replaced.
	seq uint64
	// id is the entry being sought in.
	id uint64
	// target is the position sought, which the state shows until the track reopens.
	target time.Duration
}

// reopenResult is what a reopen's goroutine opened.
type reopenResult struct {
	// dec is the decoder at the new position, or nil on failure.
	dec *decode.Decoded
	// err is the failure.
	err error
	// seq names the seek the result is for.
	seq uint64
	// start is where dec starts in the track.
	start time.Duration
}

// errDeferred is returned by a command whose reply is sent later, when work it started on
// another goroutine finishes. The command loop does not reply for it.
var errDeferred = errors.New("reply deferred")

// cancelReopen abandons the seek waiting for its track to reopen, if any, and answers it.
//
// Parameters:
//   - err: the answer, nil for a seek a later seek replaced.
func (c *Controller) cancelReopen(err error) {
	pending := c.reopening
	if pending == nil {
		return
	}

	c.reopening = nil

	pending.cancel()
	pending.answer(err)
}

// finishReopen swaps in the track a seek reopened, at a frame boundary, keeping the next track
// queued. A result for a seek that was replaced or abandoned is closed and dropped. A failed
// reopen leaves the track playing where it was. When the engine had moved on to the next track,
// the reopened one replaces everything, and its entry is current again with no error.
//
// Parameters:
//   - ctx: bounds syncing the next track when the engine had moved on.
//   - res: what the reopen's goroutine opened.
func (c *Controller) finishReopen(ctx context.Context, res *reopenResult) {
	pending := c.reopening
	if pending == nil || res.seq != pending.seq {
		closeDecoded(res.dec)

		return
	}

	c.reopening = nil

	if res.err != nil {
		pending.cancel()

		err := fmt.Errorf("seek: %w", res.err)

		// Nobody waits for a restart's answer, so a failure other than a stream that cannot seek
		// shows in the state.
		if pending.reply == nil && !errors.Is(res.err, decode.ErrNotSeekable) {
			c.state.Err = err
		}

		pending.answer(err)

		return
	}

	// The open's context bounds the stream's request, so it lives as long as the track.
	track := c.newTrack(pending.id, res.dec, pending.cancel)

	var err error

	c.sink.Flush(func() { err = c.engine.Swap(pending.heard, track, res.start) })

	if errors.Is(err, audio.ErrNotCurrent) {
		// The engine moved on while the heard track's tail played, so the reopened track
		// replaces everything, as a seek in a local track does, and its entry is current again.
		c.sink.Flush(func() { c.engine.Load(track, res.start) })

		c.ended = nil
		c.state.Err = nil
		c.state.Current = pending.id

		c.syncNext(ctx)
	}

	c.collect()

	c.state.Position = res.start
	c.state.Duration = c.length(pending.id, track)

	pending.answer(nil)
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
//   - *audio.Track: the track.
func (c *Controller) newTrack(id uint64, dec *decode.Decoded, cancel context.CancelFunc) *audio.Track {
	gain := c.gainFor(id)
	track := audio.NewTrack(dec, gain.Multiplier())

	c.loaded[track] = id
	c.applied[track] = trackGain{gain: gain, settings: c.gain}
	c.cancels[track] = cancel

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
//   - error: [errDeferred] when reply will get the result, nil when nobody waits, or
//     [decode.ErrNotSeekable] and [ErrNotFound] at once.
func (c *Controller) startReopen(ctx context.Context, heard *audio.Track, pos time.Duration, reply chan error) error {
	id := c.loaded[heard]

	entry, ok := c.queue.entry(id)
	if !ok {
		return ErrNotFound
	}

	if !c.reopener.Reopens(&entry.Item) {
		return decode.ErrNotSeekable
	}

	c.cancelReopen(nil)

	openCtx, cancel := context.WithCancel(ctx)
	item := entry.Item

	c.reopenSeq++

	seq := c.reopenSeq

	c.reopening = &reopen{heard: heard, cancel: cancel, reply: reply, seq: seq, id: id, target: pos}
	c.state.Position = pos

	c.workers.Go(func() {
		dec, start, err := reopenGuarded(openCtx, c.reopener, &item, pos)

		select {
		case c.reopened <- reopenResult{dec: dec, err: err, seq: seq, start: start}:
		case <-openCtx.Done():
			closeDecoded(dec)
		}
	})

	if reply == nil {
		return nil
	}

	return errDeferred
}

// answer sends the seek's result to whoever waits for it.
//
// Parameters:
//   - err: the result.
func (r *reopen) answer(err error) {
	if r.reply != nil {
		r.reply <- err
	}
}

// closeDecoded closes a decoder nobody plays, if there is one.
//
// Parameters:
//   - dec: the decoder, or nil.
func closeDecoded(dec *decode.Decoded) {
	if dec != nil {
		// Nothing played from the decoder, so a failed close leaves nothing to recover.
		_ = dec.Stream.Close()
	}
}

// reopenGuarded opens an item partway through, turning a panic of its source or its decoder into
// the open's failure, so a malformed file fails the seek rather than gofi.
//
// Parameters:
//   - ctx: bounds the open, and the stream for as long as it plays.
//   - reopener: opens the item.
//   - item: the item.
//   - pos: where to start.
//
// Returns:
//   - *decode.Decoded: the decoder, or nil on failure.
//   - [time.Duration]: where the decoder starts.
//   - error: an error wrapping [ErrOpenPanic], or the open's failure.
//
//nolint:nonamedreturns // The deferred recover sets them.
func reopenGuarded(
	ctx context.Context, reopener Reopener, item *Item, pos time.Duration,
) (dec *decode.Decoded, start time.Duration, err error) {
	defer func() {
		failure := openPanic(recover())
		if failure != nil {
			dec, start, err = nil, 0, failure
		}
	}()

	return reopener.OpenAt(ctx, item, pos) //nolint:wrapcheck // The reopener's failure says what failed.
}
