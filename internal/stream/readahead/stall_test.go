// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package readahead

import (
	"context"
	"io"
	"net/http"
	"testing"
	"testing/synctest"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// TestStallGuard covers a stream that sends and then stops sending:
//   - reads that get bytes in time pass them on.
//   - a read that waits past the idle limit closes the body and fails with errStalled.
//   - every read after it fails the same way.
func TestStallGuard(t *testing.T) {
	t.Parallel()

	synctest.Test(t, func(t *testing.T) {
		reader, writer := io.Pipe()
		guard := NewStallGuard(reader, time.Second)

		go func() {
			_, _ = writer.Write([]byte("first"))

			time.Sleep(500 * time.Millisecond)

			_, _ = writer.Write([]byte("second"))
		}()

		buf := make([]byte, 16)

		read, err := guard.Read(buf)
		require.NoError(t, err)
		assert.Equal(t, "first", string(buf[:read]))

		read, err = guard.Read(buf)
		require.NoError(t, err)
		assert.Equal(t, "second", string(buf[:read]), "a gap shorter than the limit is fine")

		start := time.Now()

		_, err = guard.Read(buf)
		require.ErrorIs(t, err, errStalled)
		assert.Equal(t, time.Second, time.Since(start))

		_, err = guard.Read(buf)
		require.ErrorIs(t, err, errStalled)
		require.NoError(t, guard.Close())
	})
}

// TestStallGuardEnd covers a stream that ends in time, whose end is a bare io.EOF.
func TestStallGuardEnd(t *testing.T) {
	t.Parallel()

	synctest.Test(t, func(t *testing.T) {
		reader, writer := io.Pipe()
		guard := NewStallGuard(reader, time.Second)

		go func() {
			_, _ = writer.Write([]byte("all"))
			_ = writer.Close()
		}()

		got, err := io.ReadAll(guard)
		require.NoError(t, err)
		assert.Equal(t, "all", string(got))

		read, err := guard.Read(make([]byte, 1))
		assert.Zero(t, read)
		require.Equal(t, io.EOF, err)
	})
}

// TestResumingStalled covers a track whose connection stops sending. After the idle limit it
// counts as dropped, and the rest of the file comes by a refetch.
func TestResumingStalled(t *testing.T) {
	t.Parallel()

	synctest.Test(t, func(t *testing.T) {
		reader, writer := io.Pipe()

		go func() {
			_, _ = writer.Write(file[:10])
		}()

		refetch := func(_ context.Context, at int64) (*http.Response, error) {
			return partialResponse(int(at), dropped(int(at), len(file), nil)), nil
		}

		got, err := io.ReadAll(newResuming(t.Context(), reader, 0, refetch))
		require.NoError(t, err)
		assert.Equal(t, file, got)
		_ = writer.Close()
	})
}
