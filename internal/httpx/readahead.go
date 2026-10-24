// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package httpx

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"path"
	"slices"
	"strings"
	"sync"
)

// ReadAhead reads a body on its own goroutine into a bounded buffer, so whoever reads it, such
// as the audio thread, waits on memory instead of on the network.
type ReadAhead struct {
	// body is the source being read ahead.
	body io.ReadCloser
	// err is the end of the body: io.EOF, a read failure, or errReadAheadClosed.
	err error
	// cond wakes readers when data arrives and the filler when space frees up.
	cond *sync.Cond
	// buf holds what was read and not yet consumed.
	buf bytes.Buffer
	// wg waits for the filler goroutine.
	wg sync.WaitGroup
	// mu guards buf, err and closed.
	mu sync.Mutex
	// limit is the most the buffer holds before the filler waits.
	limit int
	// closed reports whether Close was called.
	closed bool
}

// Read-ahead tuning.
const (
	// DefaultReadAhead is how much of a lossy stream is buffered: about 25 seconds of
	// 320 kbit/s MP3.
	DefaultReadAhead = 1 << 20
	// LosslessReadAhead is how much of a lossless stream is buffered: about 7 seconds of 24-bit
	// 192 kHz WAV, the densest audio gofi plays, 11 seconds or more of FLAC at that rate, and over
	// a minute of CD quality FLAC.
	LosslessReadAhead = 8 << 20
	// chunk is how much the filler reads at a time.
	chunk = 32 << 10
)

// errReadAheadClosed is returned by Read after Close.
var errReadAheadClosed = errors.New("read-ahead closed")

// losslessExtensions are the file extensions of lossless audio, which streams several times the
// bytes a second of lossy audio. An M4A file may hold ALAC.
var losslessExtensions = []string{".flac", ".wav", ".aif", ".aiff", ".ape", ".wv", ".m4a"}

var _ io.ReadCloser = (*ReadAhead)(nil)

// NewReadAhead starts reading body ahead. The caller owns the result and must close it, which
// also closes body.
//
// Parameters:
//   - body: the source to read.
//   - limit: how much to buffer, or 0 for [DefaultReadAhead].
//
// Returns:
//   - *ReadAhead: the reader.
func NewReadAhead(body io.ReadCloser, limit int) *ReadAhead {
	if limit <= 0 {
		limit = DefaultReadAhead
	}

	ahead := &ReadAhead{
		body: body, err: nil, cond: nil, buf: bytes.Buffer{}, wg: sync.WaitGroup{}, mu: sync.Mutex{},
		limit: limit, closed: false,
	}

	ahead.cond = sync.NewCond(&ahead.mu)

	ahead.wg.Go(ahead.fill)

	return ahead
}

// ReadAheadFor returns how much of a stream to buffer, by the name that gives its codec: more of
// a lossless stream, so a server or a network that stalls for a few seconds does not stop it.
//
// Parameters:
//   - name: the stream's name, whose extension gives its codec, such as track.flac.
//
// Returns:
//   - int: [LosslessReadAhead] for lossless audio, or [DefaultReadAhead].
func ReadAheadFor(name string) int {
	if slices.Contains(losslessExtensions, strings.ToLower(path.Ext(name))) {
		return LosslessReadAhead
	}

	return DefaultReadAhead
}

// Buffered returns how many bytes are read ahead and not yet read.
//
// Returns:
//   - int: the bytes in the buffer.
func (r *ReadAhead) Buffered() int {
	r.mu.Lock()
	defer r.mu.Unlock()

	return r.buf.Len()
}

// Close stops reading ahead, closes the body and waits for the filler to finish.
//
// Returns:
//   - error: the failure closing the body.
func (r *ReadAhead) Close() error {
	r.mu.Lock()

	if r.closed {
		r.mu.Unlock()

		return nil
	}

	r.closed = true
	r.cond.Broadcast()
	r.mu.Unlock()

	// Closing the body unblocks a filler waiting on the network.
	err := r.body.Close()

	r.wg.Wait()

	if err != nil {
		return fmt.Errorf("close stream: %w", err)
	}

	return nil
}

// Prime waits until the buffer holds want bytes, or as many as it can hold, or the body has
// ended, so that whoever reads next, such as the audio thread, finds data in memory.
//
// Parameters:
//   - ctx: ends the wait.
//   - want: how many bytes to wait for.
//
// Returns:
//   - error: ctx's error when it ended first.
func (r *ReadAhead) Prime(ctx context.Context, want int) error {
	stop := context.AfterFunc(ctx, func() {
		r.mu.Lock()
		r.cond.Broadcast()
		r.mu.Unlock()
	})
	defer stop()

	r.mu.Lock()
	defer r.mu.Unlock()

	want = min(want, r.limit)

	for r.buf.Len() < want && r.err == nil && !r.closed {
		err := ctx.Err()
		if err != nil {
			return fmt.Errorf("fill read-ahead: %w", err)
		}

		r.cond.Wait()
	}

	return nil
}

// Read returns buffered bytes, waiting while the buffer is empty. At the end of the body it
// returns a bare [io.EOF].
//
// Parameters:
//   - dst: where the bytes go.
//
// Returns:
//   - int: how many bytes were read.
//   - error: [io.EOF] at the end, the body's read failure, or an error after Close.
func (r *ReadAhead) Read(dst []byte) (int, error) {
	if len(dst) == 0 {
		return 0, nil
	}

	r.mu.Lock()
	defer r.mu.Unlock()

	for r.buf.Len() == 0 && r.err == nil && !r.closed {
		r.cond.Wait()
	}

	if r.closed {
		return 0, errReadAheadClosed
	}

	if r.buf.Len() == 0 {
		return 0, r.err
	}

	// The buffer is not empty, so Read cannot fail.
	read, _ := r.buf.Read(dst) //nolint:errcheck // A non-empty buffer reads without error.

	r.cond.Broadcast()

	return read, nil
}

// fill reads the body into the buffer until it ends, fails or the reader is closed.
func (r *ReadAhead) fill() {
	var scratch [chunk]byte

	for {
		read, err := r.body.Read(scratch[:])

		r.mu.Lock()

		for r.buf.Len() >= r.limit && !r.closed {
			r.cond.Wait()
		}

		if r.closed {
			r.mu.Unlock()

			return
		}

		_, _ = r.buf.Write(scratch[:read])

		if err != nil {
			// The end stays a bare io.EOF. Anything else may carry a URL, so it is redacted.
			r.err = io.EOF
			if !errors.Is(err, io.EOF) {
				r.err = Redact(err)
			}

			r.cond.Broadcast()
			r.mu.Unlock()

			return
		}

		r.cond.Broadcast()
		r.mu.Unlock()
	}
}
