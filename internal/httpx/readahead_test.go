// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package httpx

import (
	"bytes"
	"context"
	"io"
	"net/url"
	"testing"
	"testing/iotest"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// failingBody returns data, then fails with err.
type failingBody struct {
	// data is returned before the failure.
	data io.Reader
	// err is the failure.
	err error
}

// Read returns data, then err.
//
// Parameters:
//   - p: where the bytes go.
//
// Returns:
//   - int: how many bytes were read.
//   - error: err once data is used up.
func (b *failingBody) Read(p []byte) (int, error) {
	n, err := b.data.Read(p)
	if err != nil {
		return n, b.err
	}

	return n, nil
}

// Close does nothing.
//
// Returns:
//   - error: always nil.
func (*failingBody) Close() error {
	return nil
}

// blockingBody blocks every read until it is closed, like a stalled connection.
type blockingBody struct {
	// closed is closed by Close.
	closed chan struct{}
}

// Read blocks until Close.
//
// Returns:
//   - int: zero.
//   - error: io.ErrClosedPipe once closed.
func (b *blockingBody) Read([]byte) (int, error) {
	<-b.closed

	return 0, io.ErrClosedPipe
}

// Close unblocks reads.
//
// Returns:
//   - error: always nil.
func (b *blockingBody) Close() error {
	close(b.closed)

	return nil
}

// TestReadAheadReader covers the read-ahead behaving as a correct reader, with a buffer much
// smaller than the body so the filler waits for space, and ending with a bare io.EOF.
func TestReadAheadReader(t *testing.T) {
	t.Parallel()

	data := bytes.Repeat([]byte("gofi-audio-"), 20000)
	reader := NewReadAhead(io.NopCloser(bytes.NewReader(data)), 4096)

	t.Cleanup(func() { _ = reader.Close() })

	require.NoError(t, iotest.TestReader(reader, data))
}

// TestReadAheadFailure covers a body failure arriving after the buffered bytes, redacted, and
// reads after Close failing.
func TestReadAheadFailure(t *testing.T) {
	t.Parallel()

	failure := &url.Error{Op: "Get", URL: "https://x.example/rest/stream?t=secret", Err: errFake}
	reader := NewReadAhead(&failingBody{data: bytes.NewReader([]byte("abc")), err: failure}, 0)

	got, err := io.ReadAll(reader)
	assert.Equal(t, "abc", string(got))
	require.ErrorIs(t, err, errFake)
	assert.NotContains(t, err.Error(), "secret")

	require.NoError(t, reader.Close())
	require.NoError(t, reader.Close(), "closing twice is fine")

	_, err = reader.Read(make([]byte, 1))
	require.ErrorIs(t, err, errReadAheadClosed)

	n, err := reader.Read(nil)
	assert.Zero(t, n)
	require.NoError(t, err)
}

// TestReadAheadCloseWhileStalled covers Close returning while the body is stalled and a reader
// is waiting.
func TestReadAheadCloseWhileStalled(t *testing.T) {
	t.Parallel()

	reader := NewReadAhead(&blockingBody{closed: make(chan struct{})}, 0)

	done := make(chan error, 1)

	go func() {
		_, err := reader.Read(make([]byte, 8))
		done <- err
	}()

	require.NoError(t, reader.Close())
	require.ErrorIs(t, <-done, errReadAheadClosed)
}

// TestReadAheadPrime covers waiting for the buffer to fill: Prime returns once the bytes asked
// for are buffered, at the end of a shorter body, at once for more than the buffer holds once it
// is full, and with ctx's error on a stalled body.
func TestReadAheadPrime(t *testing.T) {
	t.Parallel()

	t.Run("fills", func(t *testing.T) {
		t.Parallel()

		data := bytes.Repeat([]byte("x"), 10000)
		reader := NewReadAhead(io.NopCloser(bytes.NewReader(data)), 4096)
		t.Cleanup(func() { _ = reader.Close() })

		require.NoError(t, reader.Prime(t.Context(), 1<<20), "a request past the buffer waits for a full buffer")

		reader.mu.Lock()
		buffered := reader.buf.Len()
		reader.mu.Unlock()

		assert.GreaterOrEqual(t, buffered, 4096, "the buffer holds at least its limit")
	})

	t.Run("short body", func(t *testing.T) {
		t.Parallel()

		reader := NewReadAhead(io.NopCloser(bytes.NewReader([]byte("abc"))), 0)
		t.Cleanup(func() { _ = reader.Close() })

		require.NoError(t, reader.Prime(t.Context(), 1000))

		got, err := io.ReadAll(reader)
		require.NoError(t, err)
		assert.Equal(t, "abc", string(got))
	})

	t.Run("stalled", func(t *testing.T) {
		t.Parallel()

		reader := NewReadAhead(&blockingBody{closed: make(chan struct{})}, 0)
		t.Cleanup(func() { _ = reader.Close() })

		ctx, cancel := context.WithCancel(t.Context())
		cancel()

		require.ErrorIs(t, reader.Prime(ctx, 10), context.Canceled)
	})
}

// TestReadAheadFor covers the buffer a stream gets by its name: more for lossless audio in any
// case of extension, and the default for lossy audio and names without an extension.
func TestReadAheadFor(t *testing.T) {
	t.Parallel()

	for name, want := range map[string]int{
		"song.flac": LosslessReadAhead, "track.WAV": LosslessReadAhead, "a.aiff": LosslessReadAhead,
		"b.wv": LosslessReadAhead, "c.ape": LosslessReadAhead, "d.m4a": LosslessReadAhead,
		"e.mp3": DefaultReadAhead, "f.ogg": DefaultReadAhead, "g.opus": DefaultReadAhead, "12345": DefaultReadAhead,
	} {
		assert.Equal(t, want, ReadAheadFor(name), name)
	}
}
