// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package playback

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/gopxl/beep/v2"

	"github.com/nicholas-fedor/gofi/internal/audio"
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
	OpenAt(ctx context.Context, item *Item, offset time.Duration) (*audio.Decoded, time.Duration, error)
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
	dec *audio.Decoded
	// err is the failure.
	err error
	// seq names the seek the result is for.
	seq uint64
	// start is where dec starts in the track.
	start time.Duration
}

// boundStream is a reopened track's stream with the context its request was made under, which
// bounds the stream for as long as it plays, so it ends only when the stream closes.
type boundStream struct {
	beep.StreamSeekCloser

	// cancel ends the context.
	cancel context.CancelFunc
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
		if pending.reply == nil && !errors.Is(res.err, audio.ErrNotSeekable) {
			c.state.Err = err
		}

		pending.answer(err)

		return
	}

	// The open's context bounds the stream's request, so it lives as long as the track.
	res.dec.Stream = &boundStream{StreamSeekCloser: res.dec.Stream, cancel: pending.cancel}

	track := c.newTrack(pending.id, res.dec)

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
//
// Returns:
//   - *audio.Track: the track.
func (c *Controller) newTrack(id uint64, dec *audio.Decoded) *audio.Track {
	gain := c.gainFor(id)
	track := audio.NewTrack(dec, gain.Multiplier())

	c.loaded[track] = id
	c.applied[track] = trackGain{gain: gain, settings: c.gain}

	return track
}

// reopenAt opens entry id partway through on the controller goroutine, for a track that starts
// partway through and cannot seek in place, such as a remote song resumed after a restore.
//
// Parameters:
//   - ctx: bounds the open.
//   - entry: the entry.
//   - offset: where to start.
//
// Returns:
//   - *audio.Decoded: the decoder.
//   - [time.Duration]: where it starts.
//   - error: the open failure as a [*PlayError].
func (c *Controller) reopenAt(
	ctx context.Context, entry *Entry, offset time.Duration,
) (*audio.Decoded, time.Duration, error) {
	dec, start, err := c.reopener.OpenAt(ctx, &entry.Item, offset)
	if err != nil {
		return nil, 0, openError(entry, err)
	}

	return dec, start, nil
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
//     [audio.ErrNotSeekable] and [ErrNotFound] at once.
func (c *Controller) startReopen(ctx context.Context, heard *audio.Track, pos time.Duration, reply chan error) error {
	id := c.loaded[heard]

	entry, ok := c.queue.entry(id)
	if !ok {
		return ErrNotFound
	}

	if !c.reopener.Reopens(&entry.Item) {
		return audio.ErrNotSeekable
	}

	c.cancelReopen(nil)

	openCtx, cancel := context.WithCancel(ctx)
	item := entry.Item

	c.reopenSeq++

	seq := c.reopenSeq

	c.reopening = &reopen{heard: heard, cancel: cancel, reply: reply, seq: seq, id: id, target: pos}
	c.state.Position = pos

	c.seeks.Go(func() {
		dec, start, err := c.reopener.OpenAt(openCtx, &item, pos)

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

// Close closes the stream, then ends its context.
//
// Returns:
//   - error: the failure closing the stream.
func (b *boundStream) Close() error {
	err := b.StreamSeekCloser.Close()

	b.cancel()

	if err != nil {
		return fmt.Errorf("close reopened stream: %w", err)
	}

	return nil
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
func closeDecoded(dec *audio.Decoded) {
	if dec != nil {
		// Nothing played from the decoder, so a failed close leaves nothing to recover.
		_ = dec.Stream.Close()
	}
}
