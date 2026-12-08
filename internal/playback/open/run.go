// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package open

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/nicholas-fedor/gofi/internal/audio"
	"github.com/nicholas-fedor/gofi/internal/audio/decode"
	"github.com/nicholas-fedor/gofi/internal/playback/queue"
)

// openJob is what an open's goroutine needs, copied on the controller's goroutine. The open's
// goroutine does not read the state of the jobs or of the controller.
type openJob struct {
	// opener opens the item.
	opener ItemOpener
	// resumer says where the item resumes, or is nil when the job starts it at offset.
	resumer queue.Resumer
	// entry is the entry, whose item is opened.
	entry queue.Entry
	// offset is where to start, unless the job starts the item where it resumes.
	offset time.Duration
	// partway reports whether the opener can open the item partway through.
	partway bool
}

// AtResume is the offset of a start that begins an entry where its item resumes, as the
// controller's [queue.Resumer] says, or from its start when the item does not resume. Every other
// offset, 0 included, is where the entry starts, as a restart or a restored position asks.
const AtResume time.Duration = -1

// errPanic is wrapped by the failure of an entry whose source or decoder panicked while it
// opened, such as on a malformed file.
var errPanic = errors.New("opening the entry panicked")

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

// resumeOffset returns where the job's entry starts. For a job that starts its entry where the
// item resumes, it is the position the controller's [queue.Resumer] gives, or 0 when the item
// does not resume. For any other job it is the job's offset. It runs on the open's goroutine.
//
// Parameters:
//   - ctx: bounds the lookup.
//
// Returns:
//   - [time.Duration]: where to start.
func (j *openJob) resumeOffset(ctx context.Context) time.Duration {
	if j.resumer == nil {
		return j.offset
	}

	at, ok := j.resumer.ResumeAt(ctx, &j.entry.Item)
	if !ok || at <= 0 {
		return 0
	}

	return at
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

// closeDecoded closes a decoder nobody plays, if there is one.
//
// Parameters:
//   - dec: the decoder, or nil.
func closeDecoded(dec *decode.Decoded) {
	if dec != nil {
		// A failed close of a decoder that never played leaves nothing to recover.
		_ = dec.Stream.Close()
	}
}

// openError wraps an entry's open failure as a [queue.PlayError].
//
// Parameters:
//   - entry: the entry.
//   - err: the failure.
//
// Returns:
//   - error: the *PlayError.
func openError(entry *queue.Entry, err error) error {
	return &queue.PlayError{Err: err, Op: "open", Title: entry.Item.Title, ID: entry.ID}
}

// openPanic turns what a recover returned during an open into its failure.
//
// Parameters:
//   - cause: what recover returned, or nil.
//
// Returns:
//   - error: a failure saying the open panicked, or nil when nothing panicked.
func openPanic(cause any) error {
	if cause == nil {
		return nil
	}

	return fmt.Errorf("%w: %v", errPanic, cause)
}

// reopenGuarded opens an item partway through. It turns a panic of its source or its decoder
// into the open's failure. A malformed file then fails the seek rather than gofi.
//
// Parameters:
//   - ctx: bounds the open, and the stream for as long as it plays.
//   - opener: opens the item.
//   - item: the item.
//   - pos: where to start.
//
// Returns:
//   - *decode.Decoded: the decoder, or nil on failure.
//   - [time.Duration]: where the decoder starts.
//   - error: a failure saying the open panicked, or the open's failure.
//
//nolint:nonamedreturns // The deferred recover sets them.
func reopenGuarded(
	ctx context.Context, opener ItemOpener, item *queue.Item, pos time.Duration,
) (dec *decode.Decoded, start time.Duration, err error) {
	defer func() {
		failure := openPanic(recover())
		if failure != nil {
			dec, start, err = nil, 0, failure
		}
	}()

	return opener.OpenAt(ctx, item, pos) //nolint:wrapcheck // The opener's failure says what failed.
}

// seekDecoded moves a decoder that is not yet playing to offset.
//
// Parameters:
//   - dec: the decoder.
//   - offset: where to move it.
//
// Returns:
//   - error: [audio.ErrNotSeekable] for a decoder that cannot seek, or the failure of the seek.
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
