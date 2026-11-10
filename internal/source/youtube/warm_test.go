// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package youtube

import (
	"io"
	"net/http"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/e2e/fake/youtubetest"
	"github.com/nicholas-fedor/gofi/e2e/fake/ytdlptest"
)

// drain reads a stream to its end and closes it.
//
// Parameters:
//   - t: the test.
//   - body: the stream's body.
func drain(t *testing.T, body io.ReadCloser) {
	t.Helper()

	_, err := io.Copy(io.Discard, body)
	require.NoError(t, err)
	require.NoError(t, body.Close())
}

// TestOpenUsesCache covers an open, an open again and a seek of the same video running yt-dlp
// once.
func TestOpenUsesCache(t *testing.T) {
	t.Parallel()

	data := audioFixture(t, "dash.webm")
	server := youtubetest.NewMedia(t, data)
	yt := ytdlptest.New(t, ytdlptest.Rule{Match: "--print", Stdout: youtubetest.FreshOutput(t, len(data), time.Now())})
	src := newTestSource(t, yt, server)

	for range 2 {
		stream, err := src.Open(t.Context(), "dQw4w9WgXcQ")
		require.NoError(t, err)
		drain(t, stream.Body)
	}

	sought, err := src.OpenAt(t.Context(), "dQw4w9WgXcQ", 20*time.Second)
	require.NoError(t, err)
	assert.Positive(t, sought.Start)
	require.NoError(t, sought.Body.Close())
	assert.Len(t, yt.Runs(t), 1, "the seek and the second open take the cached format")
}

// TestOpenRefusedCache covers a cached URL YouTube now refuses. The open drops it and resolves
// once more. It plays the fresh URL without yt-dlp's download.
func TestOpenRefusedCache(t *testing.T) {
	t.Parallel()

	data := audioFixture(t, "dash.webm")
	server := youtubetest.NewMedia(t, data)
	yt := ytdlptest.New(t, ytdlptest.Rule{Match: "--print", Stdout: youtubetest.FreshOutput(t, len(data), time.Now())})
	src := newTestSource(t, yt, server)

	stream, err := src.Open(t.Context(), "dQw4w9WgXcQ")
	require.NoError(t, err)
	drain(t, stream.Body)

	server.Refuse("1", http.StatusForbidden)

	stream, err = src.Open(t.Context(), "dQw4w9WgXcQ")
	require.NoError(t, err)
	readAll(t, stream.Body, data)

	runs := yt.Runs(t)
	require.Len(t, runs, 2, "the refused URL resolves once more")

	for _, run := range runs {
		assert.NotContains(t, run, "--output", "no run downloads")
	}

	_, sigs := server.Requests()
	assert.Equal(t, "2", sigs[len(sigs)-1], "the fresh URL plays")
}
