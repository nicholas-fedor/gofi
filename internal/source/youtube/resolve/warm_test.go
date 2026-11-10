// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package resolve

import (
	"context"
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

// TestWarm covers a warm resolving into the cache, so the format after it comes from the cache
// and runs no yt-dlp. A warm of a video already cached runs none either, until the URL's margin,
// inside which a warm resolves again.
func TestWarm(t *testing.T) {
	t.Parallel()

	yt := ytdlptest.New(t, ytdlptest.Rule{Match: "--print", Stdout: youtubetest.FreshOutput(t, 4096, testEpoch)})
	resolver := newTestResolver(yt, false)
	clock := newTestClock()

	resolver.cache.now = clock.now

	require.NoError(t, resolver.Warm(t.Context(), testVideo))
	require.NoError(t, resolver.Warm(t.Context(), testVideo))
	assert.Len(t, yt.Runs(t), 1)

	_, cached, err := resolver.Format(t.Context(), testVideo)
	require.NoError(t, err)
	assert.True(t, cached)
	assert.Len(t, yt.Runs(t), 1, "the format after a warm runs no resolve")

	clock.advance(6*time.Hour - freshMargin)

	require.NoError(t, resolver.Warm(t.Context(), testVideo))
	assert.Len(t, yt.Runs(t), 2, "a warm inside the margin resolves again")
}

// TestWarmSlots covers the cap on warms that resolve. With every slot taken, a warm of a new
// video waits and ends with its context, running nothing. A warm of a video whose resolve is in
// flight takes no slot and joins it.
func TestWarmSlots(t *testing.T) {
	t.Parallel()

	yt := ytdlptest.New(t, ytdlptest.Rule{Match: "--print", Stdout: youtubetest.FreshOutput(t, 100, time.Now())})
	resolver := newTestResolver(yt, false)

	for range warmSlots {
		resolver.slots <- struct{}{}
	}

	ctx, cancel := context.WithTimeout(t.Context(), 50*time.Millisecond)
	defer cancel()

	require.ErrorIs(t, resolver.Warm(ctx, testVideo), context.DeadlineExceeded)
	assert.Empty(t, yt.Runs(t), "a warm without a slot runs nothing")

	_, run, leads := resolver.cache.begin(testVideo)
	require.True(t, leads)

	joined := make(chan error, 1)

	go func() { joined <- resolver.Warm(t.Context(), testVideo) }()

	file := &Audio{URL: signedURL(time.Now().Add(time.Hour))}
	resolver.cache.finish(testVideo, run, file, nil, false)

	require.NoError(t, <-joined)
	assert.Empty(t, yt.Runs(t), "the joined warm ran nothing of its own")
}

// TestWarmMerges covers warms of the same video at once sharing one resolve.
func TestWarmMerges(t *testing.T) {
	t.Parallel()

	yt := ytdlptest.New(t,
		ytdlptest.Rule{Match: "--print", Stdout: youtubetest.FreshOutput(t, 100, time.Now()), Sleep: "200ms"})
	resolver := newTestResolver(yt, false)

	var group sync.WaitGroup

	for range 3 {
		group.Go(func() { assert.NoError(t, resolver.Warm(t.Context(), testVideo)) })
	}

	group.Wait()
	assert.Len(t, yt.Runs(t), 1)
}

// TestWarmCanceled covers a warm canceled while it resolves. It keeps nothing, and an open that
// waited on it resolves itself.
func TestWarmCanceled(t *testing.T) {
	t.Parallel()

	yt := ytdlptest.New(t, ytdlptest.Rule{Match: "--print", Stdout: youtubetest.FreshOutput(t, 100, time.Now())})
	resolver := newTestResolver(yt, false)

	_, run, leads := resolver.cache.begin(testVideo)
	require.True(t, leads)

	waited := make(chan error, 1)

	go func() {
		_, _, err := resolver.Format(t.Context(), testVideo)
		waited <- err
	}()

	resolver.cache.finish(testVideo, run, nil, context.Canceled, true)

	require.NoError(t, <-waited)
	assert.Len(t, yt.Runs(t), 1, "the waiting open resolved itself")

	ctx, cancel := context.WithCancel(t.Context())
	cancel()

	require.ErrorIs(t, resolver.Warm(ctx, "aaaaaaaaaaa"), context.Canceled)
	assert.False(t, resolver.cache.pending("aaaaaaaaaaa"), "a canceled warm keeps nothing")
}
