// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package ytdlp

import (
	"errors"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/internal/cause"
)

// What yt-dlp 2026.08.19 prints for the videos it cannot resolve, as its YouTube extractor
// words them.
const (
	// ageMessage is an age-restricted video's refusal without an account.
	ageMessage = "ERROR: [youtube] abcdefghijk: Sign in to confirm your age. This video may be " +
		"inappropriate for some users. Use --cookies-from-browser or --cookies for the authentication. " +
		"See  https://github.com/yt-dlp/yt-dlp/wiki/FAQ#how-do-i-pass-cookies-to-yt-dlp  for how to " +
		"manually pass cookies\n"
	// botMessage is YouTube's check that the viewer is not a bot.
	botMessage = "ERROR: [youtube] abcdefghijk: Sign in to confirm you’re not a bot. Use " +
		"--cookies-from-browser or --cookies for the authentication.\n"
	// privateMessage is a private video's refusal.
	privateMessage = "ERROR: [youtube] abcdefghijk: Private video. Sign in if you've been granted " +
		"access to this video. Use --cookies-from-browser or --cookies for the authentication.\n"
	// goneMessage is a removed video's refusal.
	goneMessage = "ERROR: [youtube] abcdefghijk: Video unavailable\n"
)

// TestRunError covers how a failed run reads, with and without a message from yt-dlp.
func TestRunError(t *testing.T) {
	t.Parallel()

	ended := errors.New("exit status 1")

	assert.Equal(t, "yt-dlp: exit status 1", (&runError{Err: ended, kind: nil, Message: ""}).Error())
	assert.Equal(t, "yt-dlp: gone", (&runError{Err: ended, kind: nil, Message: "gone"}).Error())
	require.ErrorIs(t, &runError{Err: ended, kind: nil, Message: ""}, ended)
}

// TestLastError covers picking yt-dlp's message. The last error line is picked and a long one
// is cut. Empty output gives an empty message.
func TestLastError(t *testing.T) {
	t.Parallel()

	assert.Equal(t, "second", lastError("ERROR: first\nnoise\nERROR: second\nmore noise\n"))
	assert.Empty(t, lastError(""))

	long := lastError("ERROR: " + strings.Repeat("é", messageLimit+10))
	assert.Len(t, []rune(long), messageLimit+1)
	assert.True(t, strings.HasSuffix(long, "…"))
}

// TestFailureKinds covers what each of yt-dlp's messages names, among them the ones the user's
// log holds. A sign-in YouTube requires comes before the video's availability, and so does any
// reason yt-dlp follows with its hint to pass cookies. A private video is both unavailable and
// fixed by the account's cookies, though its message asks to sign in too. YouTube's rate limit
// marks no video unavailable. A failure of the network reads as what failed, such as a server
// name that was not found.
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
				"by YouTube for up to an hour.", want: errRateLimited,
		},
		{
			msg: "[download] Got error: Failed to resolve 'rr1---sn-abc.googlevideo.com' (Name or service not " +
				"known). Giving up after 10 retries", want: errLookup,
		},
		{msg: "Unable to download webpage: <urlopen error [Errno 111] Connection refused>", want: errRefused},
		{msg: "Unable to download webpage: <urlopen error [Errno 101] Network is unreachable>", want: errUnreachable},
		{msg: "[download] Got error: The read operation timed out", want: errTimeout},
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
	assert.Equal(t, cause.SignIn, cause.Of(ErrBotCheck))
	assert.Equal(t, cause.Unavailable, cause.Of(ErrPrivate))
}
