// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package readahead

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"sync"

	"github.com/nicholas-fedor/gofi/internal/audio"
	"github.com/nicholas-fedor/gofi/internal/httpx"
)

// Reader reads a body on its own goroutine into a bounded buffer, so whoever reads it, such as the
// audio thread, waits on memory instead of on the network.
type Reader struct {
	// body is the source being read ahead.
	body io.ReadCloser
	// err is the end of the body, which is io.EOF, a read failure, or the failure of a read after
	// Close.
	err error
	// cond wakes readers when data arrives and the filler when space frees up.
	cond *sync.Cond
	// buf holds what was read and not yet consumed.
	buf bytes.Buffer
	// wg waits for the filler goroutine.
	wg sync.WaitGroup
	// mu guards the buffer, the end of the body, and the closed flag.
	mu sync.Mutex
	// limit is how many buffered bytes make the filler wait.
	limit int
	// closed reports whether Close was called.
	closed bool
}

// Read-ahead tuning.
const (
	// defaultLimit is how much of a lossy stream is buffered, about 25 seconds of 320 kbit/s MP3.
	defaultLimit = 1 << 20
	// losslessLimit is how much of a lossless stream is buffered.
	//
	// That is about 7 seconds of 24-bit 192 kHz WAV, the densest audio gofi plays. It holds 11
	// seconds or more of FLAC at that rate, and over a minute of CD quality FLAC.
	losslessLimit = 8 << 20
	// chunk is how much the filler reads at a time.
	chunk = 32 << 10
)

// errClosed is returned by Read after Close.
var errClosed = errors.New("read-ahead closed")

var _ io.ReadCloser = (*Reader)(nil)

// New starts reading a body ahead. The caller must close the reader, which also closes the body.
//
// Parameters:
//   - body: the source to read.
//   - limit: how much to buffer, or 0 for 1 MiB.
//
// Returns:
//   - *Reader: the reader.
func New(body io.ReadCloser, limit int) *Reader {
	if limit <= 0 {
		limit = defaultLimit
	}

	ahead := &Reader{
		body: body, err: nil, cond: nil, buf: bytes.Buffer{}, wg: sync.WaitGroup{}, mu: sync.Mutex{},
		limit: limit, closed: false,
	}

	ahead.cond = sync.NewCond(&ahead.mu)

	ahead.wg.Go(ahead.fill)

	return ahead
}

// LimitFor returns how much of a stream to buffer, by its codec. A lossless stream gets more, so a
// server or a network that stalls for a few seconds does not stop it.
//
// Parameters:
//   - codec: the stream's codec.
//
// Returns:
//   - int: 8 MiB for lossless audio, or 1 MiB.
func LimitFor(codec audio.Codec) int {
	switch codec {
	case audio.CodecFLAC, audio.CodecWAV, audio.CodecAIF, audio.CodecAIFF, audio.CodecAPE, audio.CodecWavPack,
		audio.CodecM4A:
		return losslessLimit
	default:
		return defaultLimit
	}
}

// Buffered returns how many bytes are read ahead and not yet read.
//
// Returns:
//   - int: the bytes in the buffer.
func (r *Reader) Buffered() int {
	r.mu.Lock()
	defer r.mu.Unlock()

	return r.buf.Len()
}

// Close stops reading ahead, closes the body, and waits for the filler to finish.
//
// Returns:
//   - error: the failure closing the body.
func (r *Reader) Close() error {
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

// Prime waits until the buffer has the requested number of bytes, capped at its limit, or until the
// body has ended. Whoever reads next, such as the audio thread, then finds data in memory.
//
// Parameters:
//   - ctx: ends the wait.
//   - want: how many bytes to wait for.
//
// Returns:
//   - error: ctx's error when it ended first.
func (r *Reader) Prime(ctx context.Context, want int) error {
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

// Read returns buffered bytes, waiting while the buffer is empty. At the end of the body it returns
// a bare [io.EOF].
//
// Parameters:
//   - dst: where the bytes go.
//
// Returns:
//   - int: how many bytes were read.
//   - error: [io.EOF] at the end, the body's read failure, or an error after Close.
func (r *Reader) Read(dst []byte) (int, error) {
	if len(dst) == 0 {
		return 0, nil
	}

	r.mu.Lock()
	defer r.mu.Unlock()

	for r.buf.Len() == 0 && r.err == nil && !r.closed {
		r.cond.Wait()
	}

	if r.closed {
		return 0, errClosed
	}

	if r.buf.Len() == 0 {
		return 0, r.err
	}

	// The buffer is not empty, so Read cannot fail.
	read, _ := r.buf.Read(dst) //nolint:errcheck // A non-empty buffer reads without error.

	r.cond.Broadcast()

	return read, nil
}

// fill reads the body into the buffer until it ends, fails, or the reader is closed.
func (r *Reader) fill() {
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
			// The end stays a bare io.EOF. Any other error is redacted, since it may contain a URL.
			r.err = io.EOF
			if !errors.Is(err, io.EOF) {
				r.err = httpx.Redact(err)
			}

			r.cond.Broadcast()
			r.mu.Unlock()

			return
		}

		r.cond.Broadcast()
		r.mu.Unlock()
	}
}
