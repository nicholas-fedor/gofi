// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package youtube

import (
	"errors"
	"slices"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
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

// TestFailureKinds covers what each of yt-dlp's messages names, among them the ones the user's
// log holds: a sign-in YouTube asks for, such as any reason yt-dlp follows with its hint to pass
// cookies, comes before the video's availability, a private video is both unavailable and fixed
// by the account's cookies, though its message asks to sign in too, and YouTube's rate limit
// marks no video unavailable.
func TestFailureKinds(t *testing.T) {
	t.Parallel()

	// tests are messages and the kind of failure they name.
	tests := []struct {
		msg  string
		want error
	}{
		{msg: "[youtube] abc: Video unavailable", want: ErrUnavailable},
		{msg: "[youtube] abc: Private video", want: ErrPrivate},
		{msg: "[youtube] abc: This video is not available", want: ErrUnavailable},
		{msg: lastError(privateMessage), want: ErrPrivate},
		{msg: lastError(goneMessage), want: ErrUnavailable},
		{
			msg: "Video unavailable. This video is no longer available because the YouTube account " +
				"associated with this video has been terminated.", want: ErrUnavailable,
		},
		{msg: "The uploader has not made this video available in your country", want: ErrUnavailable},
		{msg: "This video is not available from your location due to geo restriction", want: ErrUnavailable},
		{msg: "This video has been removed by the uploader", want: ErrUnavailable},
		{msg: lastError(ageMessage), want: ErrSignIn},
		{msg: lastError(botMessage), want: ErrBotCheck},
		{
			msg: "Join this channel to get access to members-only content like this video, and other " +
				"exclusive perks.", want: ErrSignIn,
		},
		{
			msg: "This content isn't available, try again later. The current session has been rate-limited " +
				"by YouTube for up to an hour.", want: nil,
		},
		{msg: "HTTP Error 500: Internal Server Error", want: nil},
		{msg: "Video unavailable. This video is private", want: ErrPrivate},
		{
			msg: "Login details are needed to download this content. Use --cookies-from-browser or --cookies " +
				"for the authentication.", want: ErrSignIn,
		},
		{
			msg: "This video is only available for registered users. Use --cookies-from-browser or --cookies " +
				"for the authentication.", want: ErrSignIn,
		},
		{
			msg: "Please sign in. Use --cookies-from-browser or --cookies for the authentication.", want: ErrSignIn,
		},
	}

	for _, tt := range tests {
		got := failureKind(tt.msg)
		if tt.want == nil {
			require.NoError(t, got, tt.msg)

			continue
		}

		require.ErrorIs(t, got, tt.want, tt.msg)
	}

	require.ErrorIs(t, ErrBotCheck, ErrSignIn)
	require.ErrorIs(t, ErrPrivate, ErrUnavailable)
	assert.False(t, gone(&RunError{Err: errors.New("exit 1"), kind: ErrSignIn, Message: ""}))
	assert.True(t, cookiesFix(&RunError{Err: errors.New("exit 1"), kind: ErrPrivate, Message: ""}))
	assert.False(t, cookiesFix(&RunError{Err: errors.New("exit 1"), kind: ErrUnavailable, Message: ""}))
}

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

// TestResolveWithoutCookiesFirst covers a source with browser cookies resolving a video that
// plays without them in one run without the cookie pair, and an age-restricted one in two, the
// second with it, after which the video resolves with the cookies alone.
func TestResolveWithoutCookiesFirst(t *testing.T) {
	t.Parallel()

	data := audioFixture(t, "dash.webm")
	server := newMediaServer(t, data)
	yt := newFake(t,
		fakeRule{Match: "--cookies-from-browser", Stdout: resolveOutput(t, "webm", len(data))},
		fakeRule{Match: "--print", Exit: 1, Stderr: ageMessage},
	)
	src := newCookieSource(t, yt, server)

	stream, err := src.Open(t.Context(), testVideo)
	require.NoError(t, err)
	readAll(t, stream.Body, data)

	runs := yt.runs(t)
	require.Len(t, runs, 2)
	assert.False(t, withCookies(runs[0]), "the first resolve reads no cookies")
	assert.True(t, withCookies(runs[1]), "the second resolve reads them")

	stream, err = src.Open(t.Context(), testVideo)
	require.NoError(t, err)
	drain(t, stream.Body)

	runs = yt.runs(t)
	require.Len(t, runs, 3, "the URL is not cached, so the video resolves again")
	assert.True(t, withCookies(runs[2]), "a video that needed the cookies goes straight to them")

	plain := newFake(t, fakeRule{Match: "--print", Stdout: resolveOutput(t, "webm", len(data))})

	stream, err = newCookieSource(t, plain, server).Open(t.Context(), testVideo)
	require.NoError(t, err)
	drain(t, stream.Body)

	runs = plain.runs(t)
	require.Len(t, runs, 1)
	assert.False(t, withCookies(runs[0]))
}

// TestResolveBotCheck covers YouTube's bot check: once a resolve without cookies meets it,
// every video resolves with them for botPause, then without them again.
func TestResolveBotCheck(t *testing.T) {
	t.Parallel()

	yt := newFake(t,
		fakeRule{Match: "--cookies-from-browser", Stdout: resolveOutput(t, "webm", 100)},
		fakeRule{Match: "--print", Exit: 1, Stderr: botMessage},
	)
	src := newCookieSource(t, yt, nil)
	clock := newTestClock()

	src.cache.now = clock.now

	_, err := src.resolvePlay(t.Context(), testVideo, audioFormat)
	require.NoError(t, err)

	_, err = src.resolvePlay(t.Context(), "aaaaaaaaaaa", audioFormat)
	require.NoError(t, err)

	runs := yt.runs(t)
	require.Len(t, runs, 3)
	assert.True(t, withCookies(runs[2]), "another video goes straight to the cookies")

	clock.advance(botPause)

	_, err = src.resolvePlay(t.Context(), "bbbbbbbbbbb", audioFormat)
	require.NoError(t, err)

	runs = yt.runs(t)
	require.Len(t, runs, 5)
	assert.False(t, withCookies(runs[3]), "the pause over, a resolve tries without cookies again")
}

// TestUnavailableVideos covers the videos YouTube reports unavailable: a removed one on a
// source with cookies runs no resolve with them, and is marked, so opening, seeking and
// warming it again run no yt-dlp. A private one the account cannot see either is marked after
// both resolves.
func TestUnavailableVideos(t *testing.T) {
	t.Parallel()

	yt := newFake(t, fakeRule{Match: "--print", Exit: 1, Stderr: goneMessage})
	src := newCookieSource(t, yt, nil)

	assert.False(t, src.Unavailable(testVideo))

	_, err := src.Open(t.Context(), testVideo)
	require.ErrorIs(t, err, ErrUnavailable)
	assert.True(t, src.Unavailable(testVideo))

	_, err = src.Open(t.Context(), testVideo)
	require.ErrorIs(t, err, ErrUnavailable)

	_, err = src.OpenAt(t.Context(), testVideo, time.Second)
	require.ErrorIs(t, err, ErrUnavailable)
	require.ErrorIs(t, src.Warm(t.Context(), testVideo), ErrUnavailable)

	runs := yt.runs(t)
	require.Len(t, runs, 1, "a marked video runs no yt-dlp")
	assert.False(t, withCookies(runs[0]), "a removed video runs no resolve with cookies")

	private := newFake(t, fakeRule{Match: "--print", Exit: 1, Stderr: privateMessage})
	shared := newCookieSource(t, private, nil)

	require.ErrorIs(t, shared.Warm(t.Context(), testVideo), ErrUnavailable)
	assert.Len(t, private.runs(t), 2, "a private video tries the account's cookies")
	assert.True(t, shared.Unavailable(testVideo))
}

// TestSignInIsNotUnavailable covers an age-restricted video on a source without cookies, and
// YouTube's rate limit: each fails as it is, and leaves the video unmarked, so it resolves
// again next time.
func TestSignInIsNotUnavailable(t *testing.T) {
	t.Parallel()

	for name, message := range map[string]string{
		"age":        ageMessage,
		"rate limit": "ERROR: [youtube] " + testVideo + ": This content isn't available, try again later.\n",
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()

			yt := newFake(t, fakeRule{Match: "--print", Exit: 1, Stderr: message})
			src := newTestSource(t, yt, nil)

			_, err := src.Open(t.Context(), testVideo)
			require.Error(t, err)
			require.NotErrorIs(t, err, ErrUnavailable)

			_, err = src.Open(t.Context(), testVideo)
			require.Error(t, err)
			assert.False(t, src.Unavailable(testVideo))
			assert.Len(t, yt.runs(t), 2)
		})
	}
}

// TestCookieNeedKeptOnSuccess covers a video whose resolve with cookies fails too: it keeps no
// need for the cookies, so its next resolve tries without them first again.
func TestCookieNeedKeptOnSuccess(t *testing.T) {
	t.Parallel()

	yt := newFake(t, fakeRule{Match: "--print", Exit: 1, Stderr: ageMessage})
	src := newCookieSource(t, yt, nil)

	for range 2 {
		_, err := src.resolvePlay(t.Context(), testVideo, audioFormat)
		require.ErrorIs(t, err, ErrSignIn)
	}

	runs := yt.runs(t)
	require.Len(t, runs, 4)
	assert.False(t, withCookies(runs[2]), "a failed resolve with cookies leaves nothing behind")
	assert.False(t, src.cache.wantsCookies(testVideo))
}
