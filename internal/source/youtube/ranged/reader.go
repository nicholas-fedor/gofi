// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package ranged

import (
	"context"
	"errors"
	"fmt"
	"io"
	"sync"
	"time"

	"github.com/nicholas-fedor/gofi/internal/httpx"
	"github.com/nicholas-fedor/gofi/internal/source/youtube/resolve"
)

// Reader reads a video's audio file in ranges of at most 10 MiB, one request at a time,
// from a byte onwards. It runs on the read-ahead's goroutine, never on the audio thread.
// A request YouTube refuses with 403 or 410, as it does once the signed URL expires, resolves
// the video's format again and asks again from the same byte. A connection that drops partway
// through a range, or sends nothing for 20 seconds, asks again from where it stopped.
type Reader struct {
	// ctx bounds every request and renewal, for as long as the stream plays.
	ctx context.Context //nolint:containedctx // Each range is requested under its open's lifetime.
	// cancel ends ctx, which Close does.
	cancel context.CancelFunc
	// client requests the ranges and renews the URL.
	client *Client
	// file is the format, whose URL a renewal replaces.
	file *resolve.Audio
	// body is the response of the range being read, or nil between ranges. Close closes it from
	// another goroutine, to end a read that waits on the network.
	body io.ReadCloser
	// ref is the video ID, which a renewal resolves.
	ref string
	// pos is the next byte to read.
	pos int64
	// end is the byte after the last of the range being read, or -1 for a response that holds
	// the rest of the file.
	end int64
	// size is the file's size, or -1 until a response gives it.
	size int64
	// idle is how long one read of a range may wait before the range is asked for again.
	idle time.Duration
	// drops counts the reads in a row that failed without progress.
	drops int
	// mu guards body, which Read and Close both reach.
	mu sync.Mutex
}

// Dropped connections.
const (
	// maxDrops is how many failed requests and reads in a row a stream survives before it fails.
	maxDrops = 4
	// dropPause is how long the stream waits after its first drop in a row before it asks again,
	// and each later drop in a row waits as much longer.
	dropPause = 250 * time.Millisecond
)

var _ io.ReadCloser = (*Reader)(nil)

// Open opens a stream of the media from byte first, and requests its first range. A first
// range YouTube refuses fails the open, without a renewal, so the caller can resolve the video
// again or fall back to yt-dlp's download.
//
// Parameters:
//   - ctx: bounds the stream for as long as it plays.
//   - ref: the video ID, which a renewal resolves.
//   - file: the resolved format.
//   - first: the first byte to read.
//
// Returns:
//   - *Reader: the stream, which the caller closes.
//   - error: the first request's failure, such as a [StatusError] YouTube refused it with.
func (c *Client) Open(ctx context.Context, ref string, file *resolve.Audio, first int64) (*Reader, error) {
	ctx, cancel := context.WithCancel(ctx)

	reader := &Reader{
		ctx: ctx, cancel: cancel, client: c, file: file, body: nil, ref: ref, pos: first, end: first,
		size: file.Size, idle: c.idle, drops: 0, mu: sync.Mutex{},
	}

	err := reader.request()
	if err != nil {
		_ = reader.Close()

		return nil, err
	}

	return reader, nil
}

// Close ends the stream, and with it any request or renewal in flight.
//
// Returns:
//   - error: always nil.
func (r *Reader) Close() error {
	r.cancel()
	r.closeBody()

	return nil
}

// Read reads the next bytes of the file, requesting the next range when one ends.
//
// Parameters:
//   - dst: where the bytes go.
//
// Returns:
//   - int: how many bytes were read.
//   - error: a bare [io.EOF] at the end of the file, or the request failure.
func (r *Reader) Read(dst []byte) (int, error) {
	if len(dst) == 0 {
		return 0, nil
	}

	for {
		read, err := r.step(dst)
		if read > 0 || err != nil {
			return read, err
		}
	}
}

// closeBody closes the range being read, if any.
func (r *Reader) closeBody() {
	body := r.detach()
	if body != nil {
		_ = body.Close()
	}
}

// current returns the range being read.
//
// Returns:
//   - [io.ReadCloser]: its body, or nil between ranges.
func (r *Reader) current() io.ReadCloser {
	r.mu.Lock()
	defer r.mu.Unlock()

	return r.body
}

// detach takes the range being read from the reader, for its caller to close.
//
// Returns:
//   - [io.ReadCloser]: its body, or nil between ranges.
func (r *Reader) detach() io.ReadCloser {
	r.mu.Lock()
	defer r.mu.Unlock()

	body := r.body

	r.body = nil

	return body
}

// dropped counts a connection that dropped or could not be made, and waits a moment longer
// each time before the range is asked for again.
//
// Parameters:
//   - err: the failure.
//
// Returns:
//   - error: err once 4 have failed in a row, ctx's error when it ended, or nil to ask again.
func (r *Reader) dropped(err error) error {
	if r.ctx.Err() != nil {
		return fmt.Errorf("read audio: %w", context.Cause(r.ctx))
	}

	r.drops++
	if r.drops >= maxDrops {
		return err
	}

	pause := time.NewTimer(time.Duration(r.drops) * dropPause)
	defer pause.Stop()

	select {
	case <-r.ctx.Done():
		return fmt.Errorf("read audio: %w", context.Cause(r.ctx))
	case <-pause.C:
		return nil
	}
}

// ended handles the end of a range's body. A range read to its last byte makes way for the next
// one. A body that ends early is asked for again from where it stopped.
//
// Parameters:
//   - err: the read error, [io.EOF] at the end of the body.
//
// Returns:
//   - error: the failure once reads have failed 4 times in a row, or nil to read on.
func (r *Reader) ended(err error) error {
	r.closeBody()

	if errors.Is(err, io.EOF) {
		switch {
		case r.end < 0:
			// The rest of the file came in one response.
			r.size = r.pos

			return nil
		case r.pos >= r.end:
			return nil
		case r.size < 0:
			// A file of unknown size ends with a short range.
			r.size = r.pos

			return nil
		default:
			// The body ended before its range did, so the rest is asked for again.
		}
	}

	return r.dropped(fmt.Errorf("read audio: %w", httpx.RedactHost(err)))
}

// step reads once from the range being read, requesting it first when none is.
//
// Parameters:
//   - dst: where the bytes go.
//
// Returns:
//   - int: how many bytes were read, 0 with a nil error when the next range is to be read.
//   - error: a bare [io.EOF] at the end of the file, or the failure.
func (r *Reader) step(dst []byte) (int, error) {
	if r.size >= 0 && r.pos >= r.size {
		r.closeBody()

		return 0, io.EOF
	}

	body := r.current()
	if body == nil {
		next, err := r.next()
		if next == nil {
			return 0, err
		}

		body = next
	}

	read, err := body.Read(dst)

	r.pos += int64(read)
	if read > 0 {
		r.drops = 0
	}

	if err == nil {
		return read, nil
	}

	stop := r.ended(err)

	if read > 0 {
		return read, nil
	}

	return 0, stop
}
