// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package youtube

import (
	"fmt"
	"slices"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/e2e/fake/youtubetest"
	"github.com/nicholas-fedor/gofi/e2e/fake/ytdlptest"
	"github.com/nicholas-fedor/gofi/internal/source/youtube/ytdlp"
)

// What yt-dlp 2026.08.19 prints for the videos it cannot resolve, as its YouTube extractor
// words them.
const (
	// ageMessage is an age-restricted video's refusal without an account.
	ageMessage = "ERROR: [youtube] " + testVideo + ": Sign in to confirm your age. This video may be " +
		"inappropriate for some users. Use --cookies-from-browser or --cookies for the authentication. " +
		"See  https://github.com/yt-dlp/yt-dlp/wiki/FAQ#how-do-i-pass-cookies-to-yt-dlp  for how to " +
		"manually pass cookies\n"
	// botMessage is YouTube's check that the viewer is not a bot.
	botMessage = "ERROR: [youtube] " + testVideo + ": Sign in to confirm you’re not a bot. Use " +
		"--cookies-from-browser or --cookies for the authentication.\n"
	// privateMessage is a private video's refusal.
	privateMessage = "ERROR: [youtube] " + testVideo + ": Private video. Sign in if you've been granted " +
		"access to this video. Use --cookies-from-browser or --cookies for the authentication.\n"
	// goneMessage is a removed video's refusal.
	goneMessage = "ERROR: [youtube] " + testVideo + ": Video unavailable\n"
)

// withCookies reports whether a run carries the cookie pair.
//
// Parameters:
//   - run: the run's arguments.
//
// Returns:
//   - bool: whether it reads the browser's cookies.
func withCookies(run []string) bool {
	return slices.Contains(run, "--cookies-from-browser")
}

// TestResolveWithoutCookiesFirst covers a source with browser cookies. A video that plays
// without them resolves in one run without the cookie pair. An age-restricted one resolves in
// two runs, the second with the pair. After that, the video resolves with the cookies alone.
func TestResolveWithoutCookiesFirst(t *testing.T) {
	t.Parallel()

	data := audioFixture(t, "dash.webm")
	server := youtubetest.NewMedia(t, data)
	yt := ytdlptest.New(t,
		ytdlptest.Rule{Match: "--cookies-from-browser", Stdout: youtubetest.ResolveOutput(t, "webm", len(data))},
		ytdlptest.Rule{Match: "--print", Exit: 1, Stderr: ageMessage},
	)
	src := newCookieSource(t, yt, server)

	stream, err := src.Open(t.Context(), testVideo)
	require.NoError(t, err)
	readAll(t, stream.Body, data)

	runs := yt.Runs(t)
	require.Len(t, runs, 2)
	assert.False(t, withCookies(runs[0]), "the first resolve reads no cookies")
	assert.True(t, withCookies(runs[1]), "the second resolve reads them")

	stream, err = src.Open(t.Context(), testVideo)
	require.NoError(t, err)
	drain(t, stream.Body)

	runs = yt.Runs(t)
	require.Len(t, runs, 3, "the URL is not cached, so the video resolves again")
	assert.True(t, withCookies(runs[2]), "a video that needed the cookies goes straight to them")

	plain := ytdlptest.New(t, ytdlptest.Rule{Match: "--print", Stdout: youtubetest.ResolveOutput(t, "webm", len(data))})

	stream, err = newCookieSource(t, plain, server).Open(t.Context(), testVideo)
	require.NoError(t, err)
	drain(t, stream.Body)

	runs = plain.Runs(t)
	require.Len(t, runs, 1)
	assert.False(t, withCookies(runs[0]))
}

// TestResolveBotCheck covers YouTube's bot check. Once a resolve without cookies meets it,
// every video resolves with them for ten minutes. Then videos resolve without them again.
func TestResolveBotCheck(t *testing.T) {
	t.Parallel()

	yt := ytdlptest.New(t,
		ytdlptest.Rule{Match: "--cookies-from-browser", Stdout: youtubetest.ResolveOutput(t, "webm", 100)},
		ytdlptest.Rule{Match: "--print", Exit: 1, Stderr: botMessage},
	)
	src := newCookieSource(t, yt, nil)
	clock := newTestClock()

	src.cache.now = clock.now

	_, err := src.resolvePlay(t.Context(), testVideo, ytdlp.AudioFormat)
	require.NoError(t, err)

	_, err = src.resolvePlay(t.Context(), "aaaaaaaaaaa", ytdlp.AudioFormat)
	require.NoError(t, err)

	runs := yt.Runs(t)
	require.Len(t, runs, 3)
	assert.True(t, withCookies(runs[2]), "another video goes straight to the cookies")

	clock.advance(botPause)

	_, err = src.resolvePlay(t.Context(), "bbbbbbbbbbb", ytdlp.AudioFormat)
	require.NoError(t, err)

	runs = yt.Runs(t)
	require.Len(t, runs, 5)
	assert.False(t, withCookies(runs[3]), "the pause over, a resolve tries without cookies again")
}

// TestUnavailableVideos covers the videos YouTube reports unavailable. A removed one on a
// source with cookies runs no resolve with them and is marked. So opening, seeking and warming
// it again run no yt-dlp. A private one the account cannot see either is marked after both
// resolves.
func TestUnavailableVideos(t *testing.T) {
	t.Parallel()

	yt := ytdlptest.New(t, ytdlptest.Rule{Match: "--print", Exit: 1, Stderr: goneMessage})
	src := newCookieSource(t, yt, nil)

	assert.False(t, src.Unavailable(testVideo))

	_, err := src.Open(t.Context(), testVideo)
	require.ErrorIs(t, err, ytdlp.ErrUnavailable)
	assert.True(t, src.Unavailable(testVideo))

	_, err = src.Open(t.Context(), testVideo)
	require.ErrorIs(t, err, ytdlp.ErrUnavailable)

	_, err = src.OpenAt(t.Context(), testVideo, time.Second)
	require.ErrorIs(t, err, ytdlp.ErrUnavailable)
	require.ErrorIs(t, src.Warm(t.Context(), testVideo), ytdlp.ErrUnavailable)

	runs := yt.Runs(t)
	require.Len(t, runs, 1, "a marked video runs no yt-dlp")
	assert.False(t, withCookies(runs[0]), "a removed video runs no resolve with cookies")

	private := ytdlptest.New(t, ytdlptest.Rule{Match: "--print", Exit: 1, Stderr: privateMessage})
	shared := newCookieSource(t, private, nil)

	require.ErrorIs(t, shared.Warm(t.Context(), testVideo), ytdlp.ErrUnavailable)
	assert.Len(t, private.Runs(t), 2, "a private video tries the account's cookies")
	assert.True(t, shared.Unavailable(testVideo))
}

// TestSignInIsNotUnavailable covers an age-restricted video on a source without cookies, and
// YouTube's rate limit. Each fails as it is and leaves the video unmarked, so it resolves again
// next time.
func TestSignInIsNotUnavailable(t *testing.T) {
	t.Parallel()

	for name, message := range map[string]string{
		"age":        ageMessage,
		"rate limit": "ERROR: [youtube] " + testVideo + ": This content isn't available, try again later.\n",
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()

			yt := ytdlptest.New(t, ytdlptest.Rule{Match: "--print", Exit: 1, Stderr: message})
			src := newTestSource(t, yt, nil)

			_, err := src.Open(t.Context(), testVideo)
			require.Error(t, err)
			require.NotErrorIs(t, err, ytdlp.ErrUnavailable)

			_, err = src.Open(t.Context(), testVideo)
			require.Error(t, err)
			assert.False(t, src.Unavailable(testVideo))
			assert.Len(t, yt.Runs(t), 2)
		})
	}
}

// TestCookieNeedKeptOnSuccess covers a video whose resolve with cookies fails too. It keeps no
// need for the cookies, so its next resolve tries without them first again.
func TestCookieNeedKeptOnSuccess(t *testing.T) {
	t.Parallel()

	yt := ytdlptest.New(t, ytdlptest.Rule{Match: "--print", Exit: 1, Stderr: ageMessage})
	src := newCookieSource(t, yt, nil)

	for range 2 {
		_, err := src.resolvePlay(t.Context(), testVideo, ytdlp.AudioFormat)
		require.ErrorIs(t, err, ytdlp.ErrSignIn)
	}

	runs := yt.Runs(t)
	require.Len(t, runs, 4)
	assert.False(t, withCookies(runs[2]), "a failed resolve with cookies leaves nothing behind")
	assert.False(t, src.cache.wantsCookies(testVideo))
}

// TestFailureFixes covers which failures another way can fix. A sign-in refusal is no gone
// video. Cookies fix a private video or a sign-in refusal but not a gone video.
func TestFailureFixes(t *testing.T) {
	t.Parallel()

	assert.False(t, gone(fmt.Errorf("resolve: %w", ytdlp.ErrSignIn)))
	assert.True(t, gone(fmt.Errorf("resolve: %w", ytdlp.ErrUnavailable)))
	assert.True(t, cookiesFix(fmt.Errorf("resolve: %w", ytdlp.ErrPrivate)))
	assert.True(t, cookiesFix(fmt.Errorf("resolve: %w", ytdlp.ErrSignIn)))
	assert.False(t, cookiesFix(fmt.Errorf("resolve: %w", ytdlp.ErrUnavailable)))
}
