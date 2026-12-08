// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package readahead

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"
	"sync"
	"time"

	"github.com/rs/zerolog"

	"github.com/nicholas-fedor/gofi/internal/httpx"
)

// Refetch asks again for a file the server sent, from byte first to its end, with the request
// that opened it and a Range header.
type Refetch func(ctx context.Context, first int64) (*http.Response, error)

// resuming reads a file's body as a server sends it. When the connection ends before the file
// does, it asks for the rest from the next byte and carries on, so a dropped connection does not
// end the track. A connection that stops sending for [StreamIdle] counts as dropped. It accepts
// only a response that starts at that byte. A server that cannot answer a range, such as one
// transcoding as it sends, fails the read with the dropped connection's error. It logs each
// resume to the logger ctx carries, as the player's does. Its reads and its logging never run on
// the audio thread, since only [Open] and [OpenShaped] build one, under a [Reader].
type resuming struct {
	// ctx bounds the stream and its refetches, and carries the logger.
	ctx context.Context //nolint:containedctx // The stream outlives the call that opened it.
	// body is the current connection's body.
	body io.ReadCloser
	// refetch asks for the rest of the file.
	refetch Refetch
	// broken is the error that ended the current connection before the file's end, or nil while
	// it is fine.
	broken error
	// done is closed when the reader is closed, which ends a wait between refetches.
	done chan struct{}
	// at is the next byte of the file to read.
	at int64
	// tries counts the refetches since the last byte arrived.
	tries int
	// mu guards body and closed.
	mu sync.Mutex
	// closed reports whether Close was called.
	closed bool
}

// resuming a dropped connection.
const (
	// resumeTries is how many refetches in a row may bring no byte before the read fails.
	resumeTries = 4
	// resumeWait is the wait before the second refetch in a row, doubled for each one after.
	resumeWait = 500 * time.Millisecond
)

// errResumingClosed is returned by a read after Close.
var errResumingClosed = errors.New("read from a closed stream")

// newResuming returns a reader of a response body that refetches the rest of the file when its
// connection ends before the file does.
//
// Parameters:
//   - ctx: bounds the stream and its refetches, so it must not end before the last read. The
//     resumes are logged to its logger.
//   - body: the body of the response that opened the file.
//   - start: the byte of the file body starts at.
//   - refetch: asks for the rest of the file.
//
// Returns:
//   - *resuming: the reader, which the caller closes.
func newResuming(ctx context.Context, body io.ReadCloser, start int64, refetch Refetch) *resuming {
	return &resuming{
		ctx: ctx, body: NewStallGuard(body, StreamIdle), refetch: refetch, broken: nil, done: make(chan struct{}),
		at: start, tries: 0, mu: sync.Mutex{}, closed: false,
	}
}

// Close closes the current connection and ends any wait for the next one.
//
// Returns:
//   - error: the close failure.
func (r *resuming) Close() error {
	r.mu.Lock()
	defer r.mu.Unlock()

	if r.closed {
		return nil
	}

	r.closed = true

	close(r.done)

	return r.body.Close() //nolint:wrapcheck // The body's close error says what failed.
}

// Read reads the file, refetching the rest when a connection ends before the file does. The
// file's end is a bare [io.EOF].
//
// Parameters:
//   - dst: where the bytes go.
//
// Returns:
//   - int: how many bytes were read.
//   - error: [io.EOF] at the end of the file, or the dropped connection's error, joined with the
//     refetch failure, once the rest cannot be fetched.
func (r *resuming) Read(dst []byte) (int, error) {
	for {
		if r.isClosed() {
			return 0, errResumingClosed
		}

		if r.broken != nil {
			err := r.resume()
			if err != nil {
				return 0, err
			}
		}

		read, err := r.current().Read(dst)

		r.at += int64(read)

		if read > 0 {
			r.tries = 0
		}

		if !r.drops(err) {
			if errors.Is(err, io.EOF) {
				return read, io.EOF
			}

			return read, err //nolint:wrapcheck // The read ended because the stream was closed.
		}

		r.broken = err

		if read > 0 {
			return read, nil
		}
	}
}

// current returns the current connection's body.
//
// Returns:
//   - [io.ReadCloser]: the body.
func (r *resuming) current() io.ReadCloser {
	r.mu.Lock()
	defer r.mu.Unlock()

	return r.body
}

// drops reports whether a read's error ended a connection that the rest of the file can come
// by: any failure but the file's end, while the stream is still open.
//
// Parameters:
//   - err: the read's error, or nil.
//
// Returns:
//   - bool: whether to refetch the rest.
func (r *resuming) drops(err error) bool {
	return err != nil && !errors.Is(err, io.EOF) && r.ctx.Err() == nil && !r.isClosed()
}

// isClosed reports whether Close was called.
//
// Returns:
//   - bool: whether the reader is closed.
func (r *resuming) isClosed() bool {
	r.mu.Lock()
	defer r.mu.Unlock()

	return r.closed
}

// reopen asks for the rest of the file and checks that the answer starts at the next byte.
//
// Returns:
//   - [io.ReadCloser]: the new connection's body.
//   - error: [httpx.ErrNoRanges] for an answer that does not start there, or the request failure.
func (r *resuming) reopen() (io.ReadCloser, error) {
	resp, err := r.refetch(r.ctx, r.at)
	if err != nil {
		return nil, err
	}

	_, err = httpx.Partial(resp, r.at)
	if err != nil {
		_ = resp.Body.Close()

		return nil, err //nolint:wrapcheck // The range check's failure says what the server sent.
	}

	return NewStallGuard(resp.Body, StreamIdle), nil
}

// resume replaces the dropped connection with one that sends the rest of the file, waiting
// longer before each refetch in a row that brings no byte.
//
// Returns:
//   - error: the dropped connection's error, joined with the last refetch failure, when the
//     rest cannot be fetched.
func (r *resuming) resume() error {
	cause := r.broken

	for {
		if r.tries >= resumeTries {
			return fmt.Errorf("stream ended at byte %d: %w", r.at, cause)
		}

		if r.tries > 0 && !r.wait(resumeWait<<(r.tries-1)) {
			return fmt.Errorf("stream ended at byte %d: %w", r.at, cause)
		}

		r.tries++

		body, err := r.reopen()
		if err == nil {
			r.broken = nil

			return r.swap(body, cause)
		}

		if errors.Is(err, httpx.ErrNoRanges) || r.ctx.Err() != nil || r.isClosed() {
			return fmt.Errorf("stream ended at byte %d: %w", r.at, errors.Join(cause, err))
		}

		cause = errors.Join(cause, err)
	}
}

// swap closes the dropped connection, puts body in its place and logs the resume.
//
// Parameters:
//   - body: the new connection's body.
//   - cause: why the dropped connection ended.
//
// Returns:
//   - error: the closed-stream failure when the reader was closed meanwhile.
func (r *resuming) swap(body io.ReadCloser, cause error) error {
	r.mu.Lock()
	defer r.mu.Unlock()

	if r.closed {
		_ = body.Close()

		return errResumingClosed
	}

	_ = r.body.Close()
	r.body = body

	zerolog.Ctx(r.ctx).Warn().Err(httpx.Redact(cause)).Int64("byte", r.at).
		Msg("resumed a stream whose connection ended early")

	return nil
}

// wait waits for d, or until the stream ends.
//
// Parameters:
//   - d: how long to wait.
//
// Returns:
//   - bool: whether the wait ran its course rather than the stream ending.
func (r *resuming) wait(d time.Duration) bool {
	timer := time.NewTimer(d)
	defer timer.Stop()

	select {
	case <-timer.C:
		return true
	case <-r.ctx.Done():
		return false
	case <-r.done:
		return false
	}
}
