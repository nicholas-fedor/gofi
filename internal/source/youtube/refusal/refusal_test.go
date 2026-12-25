// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package refusal

import (
	"net/http"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/internal/cause"
)

// TestOf covers what YouTube's reasons name, in its own words and in yt-dlp's.
//
// A request to sign in comes before the video's availability, and so does any reason yt-dlp follows
// with its hint to pass cookies. A private video is both unavailable and fixed by the account's cookies,
// though its reason asks to sign in too. YouTube's rate limit marks no video unavailable.
func TestOf(t *testing.T) {
	t.Parallel()

	// tests are reasons with the refusal they name.
	for _, tt := range []struct {
		want   error
		reason string
	}{
		{reason: "This video is unavailable", want: ErrUnavailable},
		{reason: "[youtube] abc: Video unavailable", want: ErrUnavailable},
		{reason: "[youtube] abc: This video is not available", want: ErrUnavailable},
		{reason: "This video has been removed for violating YouTube's policy on hate speech.", want: ErrUnavailable},
		{reason: "The uploader has not made this video available in your country", want: ErrUnavailable},
		{reason: "This video is not available from your location due to geo restriction", want: ErrUnavailable},
		{reason: "The playlist does not exist.", want: ErrUnavailable},
		{reason: "This playlist type is unviewable.", want: ErrUnavailable},
		{reason: "[youtube] abc: Private video. Sign in if you've been granted access to this video.", want: ErrPrivate},
		{reason: "Video unavailable. This video is private", want: ErrPrivate},
		{reason: "Sign in to confirm your age", want: ErrSignIn},
		{reason: "This video may be inappropriate for some users.", want: ErrSignIn},
		{reason: "Join this channel to get access to members-only content like this video", want: ErrSignIn},
		{reason: "Please sign in. Use --cookies-from-browser or --cookies for the authentication.", want: ErrSignIn},
		{reason: "Sign in to confirm you’re not a bot", want: ErrBotCheck},
		{
			reason: "This content isn't available, try again later. The current session has been rate-limited by YouTube " +
				"for up to an hour.", want: errRateLimited,
		},
	} {
		require.ErrorIs(t, Of(tt.reason), tt.want, tt.reason)
	}

	require.NoError(t, Of("HTTP Error 500: Internal Server Error"))
	require.NoError(t, Of(""))
}

// TestMatch covers the errors a message names. The first match in the list is returned,
// whatever the case of the message's letters.
func TestMatch(t *testing.T) {
	t.Parallel()

	list := []Named{
		{Err: ErrPrivate, Phrases: []string{"no one", "is private"}}, {Err: ErrSignIn, Phrases: []string{"sign in"}},
	}

	require.ErrorIs(t, Match("Sign in, this IS PRIVATE", list), ErrPrivate)
	require.ErrorIs(t, Match("SIGN IN", list), ErrSignIn)
	require.NoError(t, Match("signed", list))
	require.NoError(t, Match("sign in", nil))
}

// TestStatus covers what an HTTP status says went wrong. One that refuses the request itself is of no kind,
// since it says nothing of the video.
func TestStatus(t *testing.T) {
	t.Parallel()

	for code, want := range map[int]cause.Kind{
		http.StatusBadRequest:         cause.Unknown,
		http.StatusUnauthorized:       cause.Unknown,
		http.StatusForbidden:          cause.Unknown,
		http.StatusNotFound:           cause.Unknown,
		http.StatusGone:               cause.Unknown,
		http.StatusTooManyRequests:    cause.RateLimited,
		http.StatusServiceUnavailable: cause.ServerError,
	} {
		t.Run(http.StatusText(code), func(t *testing.T) {
			t.Parallel()

			assert.Equal(t, want, cause.Of(Status(code)))
		})
	}

	assert.EqualError(t, Status(http.StatusForbidden), "request refused: HTTP 403")
}

// TestCauses covers what each refusal tells the user went wrong, and the wider refusal it matches.
func TestCauses(t *testing.T) {
	t.Parallel()

	require.ErrorIs(t, ErrBotCheck, ErrSignIn)
	require.ErrorIs(t, ErrPrivate, ErrUnavailable)
	assert.Equal(t, cause.SignIn, cause.Of(ErrBotCheck))
	assert.Equal(t, cause.Unavailable, cause.Of(ErrPrivate))
	assert.Equal(t, cause.RateLimited, cause.Of(errRateLimited))
}
