// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package youtube

import (
	"bytes"
	"io"
	"net/http"
	"testing"
	"testing/iotest"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/e2e/fake/youtubetest"
	"github.com/nicholas-fedor/gofi/e2e/fake/ytdlptest"
)

// testChunk is the range size the tests read in, small so a fixture takes many ranges.
const testChunk = 16 << 10

// testMedia returns a resolved format of the fixture data under sig, read in ranges of 16 KiB.
//
// Parameters:
//   - data: the file.
//   - sig: the URL's sig value.
//
// Returns:
//   - *resolvedAudio: the format.
func testMedia(data []byte, sig string) *resolvedAudio {
	return &resolvedAudio{
		header: http.Header{"User-Agent": {"Mozilla/5.0 (fake)"}}, formatID: "251", ext: "webm", protocol: "https",
		url: "https://rr1---sn-fake.googlevideo.com/videoplayback?expire=1&sig=" + sig, size: int64(len(data)),
		chunk: testChunk,
	}
}

// TestRangedReader covers reading a file in ranges. Every byte comes back, in ranges of the
// chunk size one after another. Each range carries the format's headers, and the end is a bare
// io.EOF.
func TestRangedReader(t *testing.T) {
	t.Parallel()

	data := audioFixture(t, "dash.webm")
	server := youtubetest.NewMedia(t, data)
	src := newTestSource(t, ytdlptest.New(t), server)

	reader := newRangedReader(t.Context(), src, "dQw4w9WgXcQ", testMedia(data, "0"), 0)
	t.Cleanup(func() { _ = reader.Close() })

	require.NoError(t, iotest.TestReader(reader, data))

	ranges, _ := server.Requests()
	require.NotEmpty(t, ranges)
	assert.Equal(t, "bytes=0-16383", ranges[0])
	assert.Equal(t, "bytes=16384-32767", ranges[1])
}

// TestRangedReaderFrom covers reading from a byte partway through, and a size the format does
// not give, which the first response does.
func TestRangedReaderFrom(t *testing.T) {
	t.Parallel()

	data := audioFixture(t, "dash.m4a")
	server := youtubetest.NewMedia(t, data)
	file := testMedia(data, "0")
	file.size = -1

	reader := newRangedReader(t.Context(), newTestSource(t, ytdlptest.New(t), server), "dQw4w9WgXcQ", file, 1000)
	t.Cleanup(func() { _ = reader.Close() })

	got, err := io.ReadAll(reader)
	require.NoError(t, err)
	assert.True(t, bytes.Equal(data[1000:], got), "the file from byte 1000")
}

// TestRangedReaderReconnects covers a connection that drops partway through a range. The rest
// of the range is asked for again from where it stopped, and every byte comes back once.
func TestRangedReaderReconnects(t *testing.T) {
	t.Parallel()

	data := audioFixture(t, "dash.webm")
	server := youtubetest.NewMedia(t, data)
	server.DropAfter(1000)

	reader := newRangedReader(t.Context(), newTestSource(t, ytdlptest.New(t), server), "dQw4w9WgXcQ", testMedia(data, "0"), 0)
	t.Cleanup(func() { _ = reader.Close() })

	got, err := io.ReadAll(reader)
	require.NoError(t, err)
	assert.True(t, bytes.Equal(data, got))

	ranges, _ := server.Requests()
	assert.Equal(t, []string{"bytes=0-16383", "bytes=1000-17383"}, ranges[:2])
}

// TestRangedReaderStalls covers a connection that stops sending partway through a range. Once a
// read waits longer than the reader's idle limit, the rest of the range is asked for again from
// where it stopped. Every byte comes back once.
func TestRangedReaderStalls(t *testing.T) {
	t.Parallel()

	data := audioFixture(t, "dash.webm")
	server := youtubetest.NewMedia(t, data)
	server.StallAfter(1000)

	reader := newRangedReader(t.Context(), newTestSource(t, ytdlptest.New(t), server), "dQw4w9WgXcQ", testMedia(data, "0"), 0)
	reader.idle = 50 * time.Millisecond
	t.Cleanup(func() { _ = reader.Close() })

	type result struct {
		err error
		got []byte
	}

	done := make(chan result, 1)

	go func() {
		got, err := io.ReadAll(reader)
		done <- result{err: err, got: got}
	}()

	select {
	case read := <-done:
		require.NoError(t, read.err)
		assert.True(t, bytes.Equal(data, read.got))
	case <-time.After(5 * time.Second):
		require.Fail(t, "the stalled connection was never given up")
	}

	ranges, _ := server.Requests()
	assert.Equal(t, []string{"bytes=0-16383", "bytes=1000-17383"}, ranges[:2])
}

// TestRangedReaderClosed covers reading after Close, which fails without a request.
func TestRangedReaderClosed(t *testing.T) {
	t.Parallel()

	data := audioFixture(t, "dash.webm")
	server := youtubetest.NewMedia(t, data)

	reader := newRangedReader(t.Context(), newTestSource(t, ytdlptest.New(t), server), "dQw4w9WgXcQ", testMedia(data, "0"), 0)
	require.NoError(t, reader.Close())

	_, err := reader.Read(make([]byte, 10))
	require.Error(t, err)

	read, err := reader.Read(nil)
	assert.Zero(t, read)
	require.NoError(t, err)
}
