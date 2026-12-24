// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package ranged

import (
	"bytes"
	"io"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"testing"
	"testing/iotest"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/e2e/fake/youtubetest"
	"github.com/nicholas-fedor/gofi/e2e/fake/ytdlptest"
	"github.com/nicholas-fedor/gofi/internal/source/youtube/innertube"
	"github.com/nicholas-fedor/gofi/internal/source/youtube/resolve"
	"github.com/nicholas-fedor/gofi/internal/stream/readahead"
)

// The tests' streams.
const (
	// testChunk is the range size the tests read in, small so a fixture takes many ranges.
	testChunk = 16 << 10
	// testIdle is how long a test's read waits on a range before asking for it again.
	testIdle = readahead.StreamIdle
)

// TestMain runs the test binary as the fake yt-dlp when a test's renewal starts it as one, so no
// test runs the real yt-dlp or reaches YouTube.
func TestMain(m *testing.M) {
	if code, faking := ytdlptest.AnswerRun(); faking {
		os.Exit(code)
	}

	os.Exit(m.Run())
}

// audioFixture reads an audio fixture of the seek package, which keeps the files laid out as
// YouTube's audio formats are.
//
// Parameters:
//   - t: the test.
//   - name: the file's name.
//
// Returns:
//   - []byte: the file.
func audioFixture(t *testing.T, name string) []byte {
	t.Helper()

	data, err := os.ReadFile(filepath.Join("..", "..", "..", "stream", "seek", "testdata", name))
	require.NoError(t, err)

	return data
}

// newTestClient returns a client that fetches from server and renews through the fake. Its resolver has
// no network, which leaves the videos to yt-dlp. It trusts every address, since the server listens on
// the loopback address. It has no DNS lookup, which only a URL with a backup host needs.
//
// Parameters:
//   - yt: the fake yt-dlp.
//   - server: the media server.
//   - idle: how long a read waits on a range before asking for it again.
//
// Returns:
//   - *Client: the client.
func newTestClient(yt *ytdlptest.Fake, server *youtubetest.Media, idle time.Duration) *Client {
	offline := youtubetest.Offline()
	resolver := resolve.New(&resolve.Config{
		Tube: innertube.NewClient(offline, ""), Runner: yt.Runner(), Client: offline, Cookies: nil,
		Trusts: func(*url.URL) bool { return true }, Lookup: nil,
	})

	return NewClient(server.Server().Client(), resolver, idle)
}

// testMedia returns a resolved format of the fixture data under sig on server, read in ranges of 16
// KiB.
//
// Parameters:
//   - server: the media server.
//   - data: the file.
//   - sig: the URL's sig value.
//
// Returns:
//   - *resolve.Audio: the format.
func testMedia(server *youtubetest.Media, data []byte, sig string) *resolve.Audio {
	return &resolve.Audio{
		Header: http.Header{"User-Agent": {"Mozilla/5.0 (fake)"}}, FormatID: "251",
		URL: server.Server().URL + "/videoplayback?expire=1&sig=" + sig, Size: int64(len(data)), Chunk: testChunk,
	}
}

// TestRangedReader covers reading a file in ranges. Every byte comes back, in ranges of the chunk
// size one after another. Each range's request has the format's headers, and the end is a bare
// io.EOF.
func TestRangedReader(t *testing.T) {
	t.Parallel()

	data := audioFixture(t, "dash.webm")
	server := youtubetest.NewMedia(t, data)

	reader, err := newTestClient(ytdlptest.New(t), server, testIdle).
		Open(t.Context(), "dQw4w9WgXcQ", testMedia(server, data, "0"), 0)
	require.NoError(t, err)
	t.Cleanup(func() { _ = reader.Close() })

	require.NoError(t, iotest.TestReader(reader, data))

	ranges, _ := server.Requests()
	require.NotEmpty(t, ranges)
	assert.Equal(t, "bytes=0-16383", ranges[0])
	assert.Equal(t, "bytes=16384-32767", ranges[1])
}

// TestRangedReaderFrom covers reading from a byte partway through, and a size the format does not
// give, which the first response does.
func TestRangedReaderFrom(t *testing.T) {
	t.Parallel()

	data := audioFixture(t, "dash.m4a")
	server := youtubetest.NewMedia(t, data)
	file := testMedia(server, data, "0")
	file.Size = -1

	reader, err := newTestClient(ytdlptest.New(t), server, testIdle).Open(t.Context(), "dQw4w9WgXcQ", file, 1000)
	require.NoError(t, err)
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

	reader, err := newTestClient(ytdlptest.New(t), server, testIdle).
		Open(t.Context(), "dQw4w9WgXcQ", testMedia(server, data, "0"), 0)
	require.NoError(t, err)
	t.Cleanup(func() { _ = reader.Close() })

	got, err := io.ReadAll(reader)
	require.NoError(t, err)
	assert.True(t, bytes.Equal(data, got))

	ranges, _ := server.Requests()
	assert.Equal(t, []string{"bytes=0-16383", "bytes=1000-17383"}, ranges[:2])
}

// TestRangedReaderStalls covers a connection that stops sending partway through a range. Once a
// read waits longer than the reader's idle limit, the rest of the range is asked for again from
// where it stopped, and every byte comes back once.
func TestRangedReaderStalls(t *testing.T) {
	t.Parallel()

	data := audioFixture(t, "dash.webm")
	server := youtubetest.NewMedia(t, data)
	server.StallAfter(1000)

	reader, err := newTestClient(ytdlptest.New(t), server, 50*time.Millisecond).
		Open(t.Context(), "dQw4w9WgXcQ", testMedia(server, data, "0"), 0)
	require.NoError(t, err)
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

	reader, err := newTestClient(ytdlptest.New(t), server, testIdle).
		Open(t.Context(), "dQw4w9WgXcQ", testMedia(server, data, "0"), 0)
	require.NoError(t, err)
	require.NoError(t, reader.Close())

	_, err = reader.Read(make([]byte, 10))
	require.Error(t, err)

	read, err := reader.Read(nil)
	assert.Zero(t, read)
	require.NoError(t, err)

	ranges, _ := server.Requests()
	assert.Len(t, ranges, 1, "the read after Close requests nothing")
}

// TestRangedReaderRefused covers an open whose first range YouTube refuses. The open fails with the
// refusal and hands out no stream, without asking for a fresh URL.
func TestRangedReaderRefused(t *testing.T) {
	t.Parallel()

	data := audioFixture(t, "dash.webm")
	server := youtubetest.NewMedia(t, data)
	server.Refuse("0", http.StatusForbidden)

	yt := ytdlptest.New(t)

	reader, err := newTestClient(yt, server, testIdle).Open(t.Context(), "dQw4w9WgXcQ", testMedia(server, data, "0"), 0)
	require.ErrorIs(t, err, ErrRefused)
	assert.Nil(t, reader)
	assert.Empty(t, yt.Runs(t), "the open renews nothing")
}
