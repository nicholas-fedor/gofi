// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package youtube

import (
	"context"
	"io"
	"net/http"
	"strconv"
	"sync"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/e2e/fake/youtubetest"
	"github.com/nicholas-fedor/gofi/e2e/fake/ytdlptest"
)

// testVideo is the video the tests resolve.
const testVideo = "dQw4w9WgXcQ"

// freshOutput prints a resolve whose URL expires six hours after a time, and carries sig={{n}}.
//
// Parameters:
//   - t: the test.
//   - size: the file's size.
//   - from: the time the URL's lifetime counts from.
//
// Returns:
//   - string: the output.
func freshOutput(t *testing.T, size int, from time.Time) string {
	t.Helper()

	format := youtubetest.ResolvedFormat("webm", size)
	format["url"] = "https://rr1---sn-fake.googlevideo.com/videoplayback?expire=" +
		strconv.FormatInt(from.Add(6*time.Hour).Unix(), 10) + "&sig={{n}}"

	return youtubetest.ResolveLine(t, format)
}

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
// once, and an open after the URL's margin running it again.
func TestOpenUsesCache(t *testing.T) {
	t.Parallel()

	data := audioFixture(t, "dash.webm")
	server := youtubetest.NewMedia(t, data)
	yt := ytdlptest.New(t, ytdlptest.Rule{Match: "--print", Stdout: freshOutput(t, len(data), testEpoch)})
	src := newTestSource(t, yt, server)
	clock := newTestClock()

	src.cache.now = clock.now

	for range 2 {
		stream, err := src.Open(t.Context(), testVideo)
		require.NoError(t, err)
		drain(t, stream.Body)
	}

	sought, err := src.OpenAt(t.Context(), testVideo, 20*time.Second)
	require.NoError(t, err)
	assert.Positive(t, sought.Start)
	require.NoError(t, sought.Body.Close())
	assert.Len(t, yt.Runs(t), 1, "the seek and the second open take the cached format")

	clock.advance(6*time.Hour - freshMargin)

	stream, err := src.Open(t.Context(), testVideo)
	require.NoError(t, err)
	drain(t, stream.Body)
	assert.Len(t, yt.Runs(t), 2, "an open inside the margin resolves again")
}

// TestOpenRefusedCache covers a cached URL YouTube now refuses. The open drops it and resolves
// once more. It plays the fresh URL without yt-dlp's download.
func TestOpenRefusedCache(t *testing.T) {
	t.Parallel()

	data := audioFixture(t, "dash.webm")
	server := youtubetest.NewMedia(t, data)
	yt := ytdlptest.New(t, ytdlptest.Rule{Match: "--print", Stdout: freshOutput(t, len(data), time.Now())})
	src := newTestSource(t, yt, server)

	stream, err := src.Open(t.Context(), testVideo)
	require.NoError(t, err)
	drain(t, stream.Body)

	server.Refuse("1", http.StatusForbidden)

	stream, err = src.Open(t.Context(), testVideo)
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

// TestWarm covers a warm resolving into the cache, so the open after it runs no yt-dlp. A warm
// of a video already cached runs none either.
func TestWarm(t *testing.T) {
	t.Parallel()

	data := audioFixture(t, "dash.webm")
	server := youtubetest.NewMedia(t, data)
	yt := ytdlptest.New(t, ytdlptest.Rule{Match: "--print", Stdout: freshOutput(t, len(data), time.Now())})
	src := newTestSource(t, yt, server)

	require.NoError(t, src.Warm(t.Context(), testVideo))
	require.NoError(t, src.Warm(t.Context(), testVideo))
	assert.Len(t, yt.Runs(t), 1)

	stream, err := src.Open(t.Context(), testVideo)
	require.NoError(t, err)
	readAll(t, stream.Body, data)
	assert.Len(t, yt.Runs(t), 1, "the open after a warm runs no resolve")
}

// TestWarmFetchesNothing covers a warm playing nothing: it resolves and requests no audio.
func TestWarmFetchesNothing(t *testing.T) {
	t.Parallel()

	data := audioFixture(t, "dash.webm")
	server := youtubetest.NewMedia(t, data)
	yt := ytdlptest.New(t, ytdlptest.Rule{Match: "--print", Stdout: freshOutput(t, len(data), time.Now())})

	require.NoError(t, newTestSource(t, yt, server).Warm(t.Context(), testVideo))
	assert.Empty(t, server.RequestPaths())
}

// TestWarmSlots covers the cap on warms that resolve. With every slot taken, a warm of a new
// video waits and ends with its context, running nothing. A warm of a video whose resolve is in
// flight takes no slot and joins it.
func TestWarmSlots(t *testing.T) {
	t.Parallel()

	yt := ytdlptest.New(t, ytdlptest.Rule{Match: "--print", Stdout: freshOutput(t, 100, time.Now())})
	src := newTestSource(t, yt, nil)

	for range warmSlots {
		src.slots <- struct{}{}
	}

	ctx, cancel := context.WithTimeout(t.Context(), 50*time.Millisecond)
	defer cancel()

	require.ErrorIs(t, src.Warm(ctx, testVideo), context.DeadlineExceeded)
	assert.Empty(t, yt.Runs(t), "a warm without a slot runs nothing")

	_, run, leads := src.cache.begin(testVideo)
	require.True(t, leads)

	joined := make(chan error, 1)

	go func() { joined <- src.Warm(t.Context(), testVideo) }()

	file := &resolvedAudio{url: signedURL(time.Now().Add(time.Hour))}
	src.cache.finish(testVideo, run, file, nil, false)

	require.NoError(t, <-joined)
	assert.Empty(t, yt.Runs(t), "the joined warm ran nothing of its own")
}

// TestWarmMerges covers warms of the same video at once sharing one resolve.
func TestWarmMerges(t *testing.T) {
	t.Parallel()

	yt := ytdlptest.New(t, ytdlptest.Rule{Match: "--print", Stdout: freshOutput(t, 100, time.Now()), Sleep: "200ms"})
	src := newTestSource(t, yt, nil)

	var group sync.WaitGroup

	for range 3 {
		group.Go(func() { assert.NoError(t, src.Warm(t.Context(), testVideo)) })
	}

	group.Wait()
	assert.Len(t, yt.Runs(t), 1)
}

// TestWarmCanceled covers a warm canceled while it resolves. It keeps nothing, and an open that
// waited on it resolves itself.
func TestWarmCanceled(t *testing.T) {
	t.Parallel()

	yt := ytdlptest.New(t, ytdlptest.Rule{Match: "--print", Stdout: freshOutput(t, 100, time.Now())})
	src := newTestSource(t, yt, nil)

	_, run, leads := src.cache.begin(testVideo)
	require.True(t, leads)

	waited := make(chan error, 1)

	go func() {
		_, _, err := src.media(t.Context(), testVideo)
		waited <- err
	}()

	src.cache.finish(testVideo, run, nil, context.Canceled, true)

	require.NoError(t, <-waited)
	assert.Len(t, yt.Runs(t), 1, "the waiting open resolved itself")

	ctx, cancel := context.WithCancel(t.Context())
	cancel()

	require.ErrorIs(t, src.Warm(ctx, "aaaaaaaaaaa"), context.Canceled)
	assert.False(t, src.cache.pending("aaaaaaaaaaa"), "a canceled warm keeps nothing")
}
