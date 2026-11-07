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
	"github.com/nicholas-fedor/gofi/internal/playback/queue"
)

// opening is an entry opening on a goroutine of its own, so the controller keeps answering
// while a slow source answers. It is either the current entry, which the state shows as
// loading, or the entry to follow the decoding track for gapless playback.
type opening struct {
	// cancel ends the open. Once the entry opened, it also ends the stream it opened.
	cancel context.CancelFunc
	// failures are why the entries tried in a row before this one failed to open, first first.
	failures []error
	// entry is the entry, as it was queued when the open started.
	entry queue.Entry
	// gen tells this open's result from those of the opens before it.
	gen uint64
	// chosen is the entry playback was asked to start, which stays current when nothing opens.
	// It is 0 for an open of the entry to follow the decoding track.
	chosen uint64
	// target is where a seek made while the current entry opens moves it once it opens.
	target time.Duration
	// seek reports whether a seek made while the current entry opens waits for it.
	seek bool
}

// openJob is what an open's goroutine needs. It is copied off the controller goroutine, so the
// goroutine reads no controller state.
type openJob struct {
	// opener opens the item.
	opener Opener
	// resumer says where the item resumes, or is nil when the job starts it at offset.
	resumer queue.Resumer
	// entry is the entry, whose item is opened.
	entry queue.Entry
	// offset is where to start, unless resumer says where the item resumes.
	offset time.Duration
	// partway reports whether the opener can open the item partway through.
	partway bool
}

// openResult is what an open's goroutine opened.
type openResult struct {
	// dec is the decoder, or nil on failure.
	dec *decode.Decoded
	// err is the failure, a [*queue.PlayError].
	err error
	// gen names the open the result is for.
	gen uint64
	// start is where dec starts in the track.
	start time.Duration
}

// cancelOpens abandons the opens of the current entry and of the entry to follow it. Their
// results are closed when they come.
func (c *Controller) cancelOpens() {
	c.cancelLoading()
	c.cancelAhead()
}

// cancelLoading abandons the open of the current entry, if any.
func (c *Controller) cancelLoading() {
	if c.loading != nil {
		c.loading.cancel()

		c.loading = nil
	}
}

// finishOpen takes in what an open's goroutine opened. For the current entry, it loads the entry,
// or tries the next one when it failed. For the entry to follow the decoding track, it queues the
// entry, or tries the next one. A result for an open that was abandoned is closed and dropped.
//
// Parameters:
//   - ctx: the controller's context, which bounds the opens that follow.
//   - res: what the open's goroutine opened.
func (c *Controller) finishOpen(ctx context.Context, res *openResult) {
	switch {
	case c.loading != nil && c.loading.gen == res.gen:
		pending := c.loading

		c.loading = nil

		if res.err != nil {
			closeDecoded(res.dec)
			pending.cancel()
			c.failLoad(ctx, pending, res.err)

			return
		}

		c.finishLoad(ctx, pending, res.dec, res.start)
	case c.ahead != nil && c.ahead.gen == res.gen:
		c.finishAhead(ctx, res)
	default:
		closeDecoded(res.dec)
	}
}

// startOpen starts opening entry at offset on a goroutine of its own. Its result comes back on
// c.opened. When the open is abandoned first, the goroutine closes what it opened instead.
//
// Parameters:
//   - ctx: the controller's context, which bounds the open and the stream it opens.
//   - entry: the entry.
//   - offset: where to start, or -1 for where its item resumes, which the goroutine
//     asks the controller's [queue.Resumer]. A track that cannot seek in place opens partway through
//     when its source can open it there, such as a remote song resumed after a restore.
//   - failures: why the entries tried in a row before this one failed to open.
//
// Returns:
//   - *opening: the open, which the caller keeps as c.loading or c.ahead.
func (c *Controller) startOpen(ctx context.Context, entry *queue.Entry, offset time.Duration,
	failures []error,
) *opening {
	openCtx, cancel := context.WithCancel(ctx)

	job := openJob{opener: c.opener, resumer: nil, entry: *entry, offset: max(offset, 0), partway: false}
	if offset == atResume {
		job.resumer = c.resumer
	}

	// Where an entry resumes is known only on the open's goroutine, so every open its source
	// can start partway through may start there.
	job.partway = c.opener.CanOpenAt(&entry.Item)

	c.openGen++

	gen, results := c.openGen, c.opened

	c.workers.Go(func() {
		dec, start, err := job.run(openCtx)

		select {
		case results <- openResult{dec: dec, err: err, gen: gen, start: start}:
		case <-openCtx.Done():
			closeDecoded(dec)
		}
	})

	return &opening{
		cancel: cancel, failures: failures, entry: *entry, gen: gen, chosen: 0, target: 0, seek: false,
	}
}

// openAt opens the job's entry from its start and moves it to offset. A decoder that cannot seek
// stays at its start, and one whose seek fails opens again from its start.
//
// Parameters:
//   - ctx: bounds the open, and the stream for as long as it plays.
//   - offset: where to start.
//
// Returns:
//   - *decode.Decoded: the decoder, or nil on failure.
//   - [time.Duration]: where the decoder starts, offset or 0.
//   - error: the open failure as a [*queue.PlayError].
func (j *openJob) openAt(ctx context.Context, offset time.Duration) (*decode.Decoded, time.Duration, error) {
	dec, err := j.opener.Open(ctx, &j.entry.Item)
	if err != nil {
		return nil, 0, openError(&j.entry, err)
	}

	if offset <= 0 {
		return dec, 0, nil
	}

	err = seekDecoded(dec, offset)

	switch {
	case err == nil:
		return dec, offset, nil
	case errors.Is(err, audio.ErrNotSeekable):
		// The decoder never moved, so it plays from its start.
		return dec, 0, nil
	default:
		// A seek that failed partway leaves the decoder where nobody can tell.
		_ = dec.Stream.Close()

		return j.openAt(ctx, 0)
	}
}

// run opens the job's entry at its offset, or where its item resumes. It runs on the open's
// goroutine. An entry that cannot start there plays from its start, since only the offset
// failed, not the entry. Such an entry is a station, a stream that cannot seek, or a song its
// server cannot open partway through. A stream its server starts short of the offset is decoded
// up to it. A source or a decoder that panics, such as on a malformed file, fails the entry
// rather than gofi.
//
// Parameters:
//   - ctx: bounds the lookup and the open, and the stream for as long as it plays.
//
// Returns:
//   - *decode.Decoded: the decoder, or nil on failure.
//   - [time.Duration]: where the decoder starts: the offset, where its stream starts when
//     that lies too far from the offset to decode up to it, or 0 when the entry cannot start
//     there.
//   - error: the open failure as a [*queue.PlayError].
//
//nolint:nonamedreturns // The deferred recover sets them.
func (j *openJob) run(ctx context.Context) (dec *decode.Decoded, start time.Duration, err error) {
	defer func() {
		failure := openPanic(recover())
		if failure != nil {
			dec, start, err = nil, 0, openError(&j.entry, failure)
		}
	}()

	offset := j.resumeOffset(ctx)

	// An open abandoned while its item's resume point was looked up opens nothing.
	if ctx.Err() != nil {
		return nil, 0, openError(&j.entry, context.Cause(ctx))
	}

	if !j.partway || offset <= 0 {
		return j.openAt(ctx, offset)
	}

	dec, start, err = j.opener.OpenAt(ctx, &j.entry.Item, offset)

	switch {
	case err == nil:
		return dec, start, nil
	case errors.Is(err, audio.ErrNotSeekable):
		return j.openAt(ctx, 0)
	default:
		return nil, 0, openError(&j.entry, err)
	}
}

// openPanic turns what a recover returned during an open into its failure.
//
// Parameters:
//   - cause: what recover returned, or nil.
//
// Returns:
//   - error: an error wrapping [ErrOpenPanic], or nil when nothing panicked.
func openPanic(cause any) error {
	if cause == nil {
		return nil
	}

	return fmt.Errorf("%w: %v", ErrOpenPanic, cause)
}
