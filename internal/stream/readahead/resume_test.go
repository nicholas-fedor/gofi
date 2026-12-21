// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package readahead

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"
	"sync"
	"testing"
	"testing/synctest"
	"time"

	"github.com/rs/zerolog"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/internal/httpx"
)

// errDropped is the failure of a connection that ends partway through the file.
var errDropped = errors.New("connection reset by peer")

// droppedBody sends part of a file and then fails as a dropped connection does.
type droppedBody struct {
	// data is what arrives before the connection drops.
	data *bytes.Reader
	// err is how the connection ends, or nil to end the file with io.EOF.
	err error
	// closed reports whether the body was closed.
	closed bool
}

// lockedBuffer is a log destination safe for the reader's goroutine and the test.
type lockedBuffer struct {
	// buf holds what was written.
	buf bytes.Buffer
	// mu guards the buffer.
	mu sync.Mutex
}

// file is the whole file the tests read.
var file = []byte("0123456789abcdefghijklmnopqrstuvwxyz")

// Read reads what arrives and then fails with err.
//
// Parameters:
//   - dst: where the bytes go.
//
// Returns:
//   - int: how many bytes were read.
//   - error: err once the data runs out, or io.EOF without one.
func (b *droppedBody) Read(dst []byte) (int, error) {
	read, err := b.data.Read(dst)
	if errors.Is(err, io.EOF) && b.err != nil {
		return read, b.err
	}

	return read, err
}

// Close records the close.
//
// Returns:
//   - error: always nil.
func (b *droppedBody) Close() error {
	b.closed = true

	return nil
}

// Write appends to the buffer.
//
// Parameters:
//   - p: the bytes.
//
// Returns:
//   - int: how many bytes were written.
//   - error: always nil.
func (l *lockedBuffer) Write(p []byte) (int, error) {
	l.mu.Lock()
	defer l.mu.Unlock()

	return l.buf.Write(p)
}

// String returns what was written.
//
// Returns:
//   - string: the text.
func (l *lockedBuffer) String() string {
	l.mu.Lock()
	defer l.mu.Unlock()

	return l.buf.String()
}

// dropped returns a body of file's bytes from first to end, which fails with err there.
//
// Parameters:
//   - first: the first byte.
//   - end: the byte after the last one that arrives.
//   - err: how the connection ends, or nil for the file's end.
//
// Returns:
//   - *droppedBody: the body.
func dropped(first, end int, err error) *droppedBody {
	return &droppedBody{data: bytes.NewReader(file[first:end]), err: err, closed: false}
}

// partialResponse returns a 206 response with body for the bytes from first to the end of file.
//
// Parameters:
//   - first: the first byte.
//   - body: the body.
//
// Returns:
//   - *http.Response: the response.
func partialResponse(first int, body io.ReadCloser) *http.Response {
	header := http.Header{}
	header.Set("Content-Range", fmt.Sprintf("bytes %d-%d/%d", first, len(file)-1, len(file)))

	return &http.Response{StatusCode: http.StatusPartialContent, Header: header, Body: body}
}

// TestResumingResumes covers a file whose connections drop twice:
//   - each refetch requests the file from the next byte.
//   - the whole file arrives once, with a bare io.EOF at its end.
//   - every dropped connection is closed.
//   - each resume is logged with its byte and cause.
func TestResumingResumes(t *testing.T) {
	t.Parallel()

	var logged lockedBuffer

	ctx := zerolog.New(&logged).WithContext(t.Context())
	first := dropped(0, 10, errDropped)
	second := dropped(10, 20, io.ErrUnexpectedEOF)

	var asked []int64

	refetch := func(_ context.Context, at int64) (*http.Response, error) {
		asked = append(asked, at)
		if at == 10 {
			return partialResponse(10, second), nil
		}

		return partialResponse(int(at), dropped(int(at), len(file), nil)), nil
	}

	reader := newResuming(ctx, first, 0, refetch)

	got, err := io.ReadAll(reader)
	require.NoError(t, err)
	assert.Equal(t, file, got)
	assert.Equal(t, []int64{10, 20}, asked)
	assert.True(t, first.closed)
	assert.True(t, second.closed)

	read, err := reader.Read(make([]byte, 4))
	assert.Zero(t, read)
	require.Equal(t, io.EOF, err, "the end is a bare io.EOF")

	assert.Contains(t, logged.String(), `"byte":10`)
	assert.Contains(t, logged.String(), errDropped.Error())
	assert.Contains(t, logged.String(), "resumed a stream whose connection ended early")
	require.NoError(t, reader.Close())
}

// TestResumingStartsPartway covers a body that starts partway through the file, such as the range a
// seek requests. Its refetch starts at the byte after what arrived, counted in the file and not in
// the body.
func TestResumingStartsPartway(t *testing.T) {
	t.Parallel()

	var asked int64

	refetch := func(_ context.Context, at int64) (*http.Response, error) {
		asked = at

		return partialResponse(int(at), dropped(int(at), len(file), nil)), nil
	}

	got, err := io.ReadAll(newResuming(t.Context(), dropped(20, 25, errDropped), 20, refetch))
	require.NoError(t, err)
	assert.Equal(t, file[20:], got)
	assert.Equal(t, int64(25), asked)
}

// TestResumingRefusals covers the refetches that end the read with the dropped connection's
// error:
//   - an answer with the whole file, which a server that transcodes as it sends gives.
//   - an answer that starts at another byte.
//   - a request that fails.
func TestResumingRefusals(t *testing.T) {
	t.Parallel()

	errAsk := errors.New("no route to host")

	// tests lists each refetch outcome and the error the read fails with besides the drop's.
	tests := []struct {
		// refetch answers the refetch.
		refetch Refetch
		// want is the error the read fails with besides the drop's.
		want error
		// name names the case.
		name string
	}{
		{
			name: "whole file", want: httpx.ErrNoRanges,
			refetch: func(context.Context, int64) (*http.Response, error) {
				return &http.Response{StatusCode: http.StatusOK, Header: http.Header{}, Body: dropped(0, len(file), nil)}, nil
			},
		},
		{
			name: "another byte", want: httpx.ErrNoRanges,
			refetch: func(context.Context, int64) (*http.Response, error) {
				return partialResponse(3, dropped(3, len(file), nil)), nil
			},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			reader := newResuming(t.Context(), dropped(0, 8, errDropped), 0, tt.refetch)

			got, err := io.ReadAll(reader)
			require.ErrorIs(t, err, errDropped)
			require.ErrorIs(t, err, tt.want)
			require.ErrorContains(t, err, "stream ended at byte 8")
			assert.Equal(t, file[:8], got, "what arrived before the drop still plays")
		})
	}

	t.Run("request fails", func(t *testing.T) {
		t.Parallel()

		synctest.Test(t, func(t *testing.T) {
			asks := 0
			refetch := func(context.Context, int64) (*http.Response, error) {
				asks++

				return nil, errAsk
			}

			_, err := io.ReadAll(newResuming(t.Context(), dropped(0, 8, errDropped), 0, refetch))
			require.ErrorIs(t, err, errDropped)
			require.ErrorIs(t, err, errAsk)
			assert.Equal(t, resumeTries, asks)
		})
	})
}

// TestResumingGivesUp covers connections that keep dropping before any byte arrives. The read fails
// after 4 refetches in a row, with longer waits between them. A refetch that brings bytes starts
// the count again.
func TestResumingGivesUp(t *testing.T) {
	t.Parallel()

	synctest.Test(t, func(t *testing.T) {
		start := time.Now()
		asks := 0
		refetch := func(_ context.Context, at int64) (*http.Response, error) {
			asks++

			return partialResponse(int(at), dropped(int(at), int(at), errDropped)), nil
		}

		_, err := io.ReadAll(newResuming(t.Context(), dropped(0, 4, errDropped), 0, refetch))
		require.ErrorIs(t, err, errDropped)
		assert.Equal(t, resumeTries, asks)
		assert.Equal(t, resumeWait+2*resumeWait+4*resumeWait, time.Since(start), "the waits double")
	})

	synctest.Test(t, func(t *testing.T) {
		refetch := func(_ context.Context, at int64) (*http.Response, error) {
			// Every connection brings one byte and drops, which starts the count of refetches
			// again.
			end := min(int(at)+1, len(file))
			if end == len(file) {
				return partialResponse(int(at), dropped(int(at), end, nil)), nil
			}

			return partialResponse(int(at), dropped(int(at), end, errDropped)), nil
		}

		got, err := io.ReadAll(newResuming(t.Context(), dropped(0, 1, errDropped), 0, refetch))
		require.NoError(t, err)
		assert.Equal(t, file, got)
	})
}

// TestResumingEnds covers a stream that ends while a connection is down:
//   - a closed reader stops waiting for the next refetch.
//   - a canceled context refetches nothing.
//   - a read after Close fails.
func TestResumingEnds(t *testing.T) {
	t.Parallel()

	synctest.Test(t, func(t *testing.T) {
		var reader *resuming

		refetch := func(context.Context, int64) (*http.Response, error) {
			return nil, errors.New("down")
		}

		reader = newResuming(t.Context(), dropped(0, 4, errDropped), 0, refetch)

		done := make(chan error, 1)

		go func() {
			_, err := io.ReadAll(reader)
			done <- err
		}()

		synctest.Wait()
		require.NoError(t, reader.Close())
		require.NoError(t, reader.Close(), "a second close does nothing")
		require.ErrorIs(t, <-done, errDropped)

		_, err := reader.Read(make([]byte, 1))
		require.ErrorIs(t, err, errResumingClosed)
	})

	ctx, cancel := context.WithCancel(t.Context())
	cancel()

	asked := false
	refetch := func(context.Context, int64) (*http.Response, error) {
		asked = true

		return nil, errors.New("down")
	}

	_, err := io.ReadAll(newResuming(ctx, dropped(0, 4, errDropped), 0, refetch))
	require.ErrorIs(t, err, errDropped)
	assert.False(t, asked, "a canceled stream is not refetched")
}

// TestResumingSwapAfterClose covers a refetch that returns after the reader closed. Its body is
// closed and the read fails.
func TestResumingSwapAfterClose(t *testing.T) {
	t.Parallel()

	var reader *resuming

	late := dropped(4, len(file), nil)
	refetch := func(_ context.Context, at int64) (*http.Response, error) {
		require.NoError(t, reader.Close())

		return partialResponse(int(at), late), nil
	}

	reader = newResuming(t.Context(), dropped(0, 4, errDropped), 0, refetch)

	_, err := io.ReadAll(reader)
	require.Error(t, err)
	assert.True(t, late.closed, "the late connection is closed")
}
