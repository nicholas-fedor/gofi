// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package ytdlp

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"sync"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/internal/cause"
	"github.com/nicholas-fedor/gofi/internal/source/youtube/refusal"
	"github.com/nicholas-fedor/gofi/internal/source/youtube/ytdlp/toolchain"
)

// What yt-dlp 2026.08.19 prints for the videos it cannot resolve.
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

// TestLastError covers picking yt-dlp's message. That is the last error line, or the last line of a run
// that wrote no error line.
func TestLastError(t *testing.T) {
	t.Parallel()

	// tests are error streams with the line picked and whether it is an error line.
	for _, tt := range []struct {
		stderr  string
		want    string
		labeled bool
	}{
		{stderr: "ERROR: first\nnoise\nERROR: second\nmore noise\n", want: "second", labeled: true},
		{stderr: "Usage: yt-dlp\nbad option\n\n", want: "bad option", labeled: false},
		{stderr: "", want: "", labeled: false},
	} {
		line, labeled := lastError(tt.stderr)
		assert.Equal(t, tt.want, line)
		assert.Equal(t, tt.labeled, labeled, tt.stderr)
	}
}

// TestRunErrorOf covers describing a failed run. A long message is cut and its links are cut to their
// hosts, but the kind of failure is read from the whole line. A run that gives no reason failed because
// of yt-dlp itself.
func TestRunErrorOf(t *testing.T) {
	t.Parallel()

	ended := errors.New("exit status 1")

	long := runErrorOf(ended, "ERROR: "+strings.Repeat("é", messageLimit+10)+
		" ; please report this issue on https://github.com/yt-dlp/yt-dlp/issues\n")
	assert.Len(t, []rune(long.Message), messageLimit+1)
	assert.True(t, strings.HasSuffix(long.Message, "…"))
	require.ErrorIs(t, long, ErrFailed)

	linked := runErrorOf(ended, "ERROR: see https://host.test/path?sig=SECRET\n")
	assert.Equal(t, "see https://host.test", linked.Message)
	require.NotErrorIs(t, linked, ErrFailed, "a reason gofi does not know is no failure of yt-dlp")

	for _, stderr := range []string{"", "Traceback (most recent call last):\nTypeError: bad\n"} {
		require.ErrorIs(t, runErrorOf(ended, stderr), ErrFailed, stderr)
	}
}

// TestReason covers why a step failed that asked YouTube itself and then ran yt-dlp. The run says why.
// When yt-dlp is missing or failed itself, YouTube's own refusal does. A refusal of no known kind is
// kept beside yt-dlp's trouble.
func TestReason(t *testing.T) {
	t.Parallel()

	missing := fmt.Errorf("resolve: %w", toolchain.ErrNoYtdlp)
	failed := fmt.Errorf("resolve: %w", ErrFailed)
	unread := errors.New("no audio file")

	// tests are the two failures with the one that says why.
	for name, tt := range map[string]struct {
		asked error
		run   error
		want  error
	}{
		"the run says why":          {asked: unread, run: refusal.ErrSignIn, want: refusal.ErrSignIn},
		"the run comes first":       {asked: refusal.ErrUnavailable, run: errLookup, want: errLookup},
		"gone without yt-dlp":       {asked: refusal.ErrUnavailable, run: missing, want: refusal.ErrUnavailable},
		"gone with a failed yt-dlp": {asked: refusal.ErrUnavailable, run: failed, want: refusal.ErrUnavailable},
		"unread without yt-dlp":     {asked: unread, run: missing, want: toolchain.ErrNoYtdlp},
		"a mix by its ID":           {asked: errTimeout, run: errMix, want: errTimeout},
	} {
		require.ErrorIs(t, Reason(tt.asked, tt.run), tt.want, name)
	}

	both := Reason(unread, missing)
	require.ErrorIs(t, both, unread)
	assert.Equal(t, cause.NoYtdlp, cause.Of(both))
	assert.EqualError(t, both, "resolve: yt-dlp is not installed (YouTube itself: no audio file)")
}

// TestFallback covers asking YouTube itself first. Its answer serves, a refusal runs yt-dlp, and a caller
// that gave up starts no run. When both fail, the failure says why as Reason does.
func TestFallback(t *testing.T) {
	t.Parallel()

	gaveUp, cancel := context.WithCancel(t.Context())
	cancel()

	// tests are how YouTube and yt-dlp end with what serves and whether yt-dlp ran.
	for name, tt := range map[string]struct {
		ctx   context.Context //nolint:containedctx // Each case gives the context it asks with.
		asked error
		run   error
		err   error
		want  string
		ran   bool
	}{
		"YouTube serves": {ctx: t.Context(), want: "asked"},
		"yt-dlp serves":  {ctx: t.Context(), asked: refusal.ErrSignIn, want: "run", ran: true},
		"both fail": {
			ctx: t.Context(), asked: refusal.ErrUnavailable, run: ErrFailed, err: refusal.ErrUnavailable, ran: true,
		},
		"caller gave up": {ctx: gaveUp, asked: refusal.ErrSignIn, err: context.Canceled},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()

			ran := false

			found, err := Fallback(tt.ctx,
				func(context.Context) (string, error) { return "asked", tt.asked },
				func(context.Context) (string, error) {
					ran = true

					return "run", tt.run
				})

			require.ErrorIs(t, err, tt.err)
			assert.Equal(t, tt.want, found)
			assert.Equal(t, tt.ran, ran)
		})
	}
}

// TestPrefer covers running yt-dlp first. Its answer serves, and so does its failure when that says why.
// YouTube itself is asked when yt-dlp is missing or failed itself, unless the caller gave up.
func TestPrefer(t *testing.T) {
	t.Parallel()

	gaveUp, cancel := context.WithCancel(t.Context())
	cancel()

	// tests are how yt-dlp and YouTube end with what serves and whether YouTube was asked.
	for name, tt := range map[string]struct {
		ctx   context.Context //nolint:containedctx // Each case gives the context it asks with.
		run   error
		asked error
		err   error
		want  string
		asks  bool
	}{
		"yt-dlp serves":          {ctx: t.Context(), want: "run"},
		"the run says why":       {ctx: t.Context(), run: refusal.ErrSignIn, err: refusal.ErrSignIn},
		"served without yt-dlp":  {ctx: t.Context(), run: toolchain.ErrNoYtdlp, want: "asked", asks: true},
		"served after a failure": {ctx: t.Context(), run: ErrFailed, want: "asked", asks: true},
		"both fail": {
			ctx: t.Context(), run: ErrFailed, asked: refusal.ErrUnavailable, err: refusal.ErrUnavailable, asks: true,
		},
		"caller gave up": {ctx: gaveUp, run: ErrFailed, err: ErrFailed},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()

			asks := false

			found, err := Prefer(tt.ctx,
				func(context.Context) (string, error) { return "run", tt.run },
				func(context.Context) (string, error) {
					asks = true

					return "asked", tt.asked
				})

			require.ErrorIs(t, err, tt.err)
			assert.Equal(t, tt.want, found)
			assert.Equal(t, tt.asks, asks)
		})
	}
}

// TestEnded covers how a run ended. The end of its context comes before the exit status, since it killed
// the run. A failed run says why in its last error line.
func TestEnded(t *testing.T) {
	t.Parallel()

	stderr := &tailBuffer{data: []byte(goneMessage), mu: sync.Mutex{}, limit: stderrLimit}
	exit := errors.New("exit status 1")

	require.NoError(t, ended(t.Context(), nil, stderr))
	require.ErrorIs(t, ended(t.Context(), exit, stderr), refusal.ErrUnavailable)

	killed, cancel := context.WithCancel(t.Context())
	cancel()

	require.EqualError(t, ended(killed, exit, stderr), "yt-dlp: context canceled")
}

// TestFailureKinds covers what each of yt-dlp's messages names. YouTube's refusals read as the refusal
// package has them. A failure of the network reads as what failed, such as a server name that was not
// found. An error yt-dlp asks to report, and a video it finds no format of, are failures of its own. A mix
// it reads by its ID is a failure of the mix, not of yt-dlp.
func TestFailureKinds(t *testing.T) {
	t.Parallel()

	// tests are messages and the kind of failure they name.
	tests := []struct {
		msg  string
		want error
	}{
		{msg: "[youtube] abc: Video unavailable", want: refusal.ErrUnavailable},
		{msg: "[youtube] abc: Private video", want: refusal.ErrPrivate},
		{msg: "[youtube] abc: This video is not available", want: refusal.ErrUnavailable},
		{msg: privateMessage, want: refusal.ErrPrivate},
		{msg: goneMessage, want: refusal.ErrUnavailable},
		{
			msg: "Video unavailable. This video is no longer available because the YouTube account " +
				"associated with this video has been terminated.", want: refusal.ErrUnavailable,
		},
		{msg: "The uploader has not made this video available in your country", want: refusal.ErrUnavailable},
		{msg: "This video is not available from your location due to geo restriction", want: refusal.ErrUnavailable},
		{msg: "This video has been removed by the uploader", want: refusal.ErrUnavailable},
		{
			msg: "ERROR: [youtube:tab] MPREb_x: Failed to resolve album to playlist; please report this issue on " +
				"https://github.com/yt-dlp/yt-dlp/issues", want: refusal.ErrUnavailable,
		},
		{msg: "ERROR: [youtube:tab] MLCT: YouTube said: This playlist type is unviewable.", want: refusal.ErrUnavailable},
		{msg: "ERROR: [youtube:tab] RDfakeVideo01: YouTube said: This playlist type is unviewable.", want: errMix},
		{msg: ageMessage, want: refusal.ErrSignIn},
		{msg: botMessage, want: refusal.ErrBotCheck},
		{
			msg: "Join this channel to get access to members-only content like this video, and other " +
				"exclusive perks.", want: refusal.ErrSignIn,
		},
		{
			msg: "[download] Got error: Failed to resolve 'rr1---sn-abc.googlevideo.com' (Name or service not " +
				"known). Giving up after 10 retries", want: errLookup,
		},
		{msg: "ERROR: [youtube:tab] PLx: Failed to resolve url (does the playlist exist?)", want: nil},
		{msg: "Unable to download webpage: <urlopen error [Errno 111] Connection refused>", want: errRefused},
		{msg: "Unable to download webpage: <urlopen error [Errno 101] Network is unreachable>", want: errUnreachable},
		{msg: "[download] Got error: The read operation timed out", want: errTimeout},
		{msg: "HTTP Error 500: Internal Server Error", want: nil},
		{msg: "ERROR: [youtube] abc: Requested format is not available. Use --list-formats", want: ErrFailed},
		{msg: "ERROR: [youtube] abc: No video formats found!; please report this issue on", want: ErrFailed},
		{
			msg: "ERROR: An extractor error has occurred. (caused by KeyError('x')); please report this issue on " +
				"https://github.com/yt-dlp/yt-dlp/issues", want: ErrFailed,
		},
		{msg: "Video unavailable. This video is private", want: refusal.ErrPrivate},
		{
			msg: "Login details are needed to download this content. Use --cookies-from-browser or --cookies " +
				"for the authentication.", want: refusal.ErrSignIn,
		},
		{
			msg: "This video is only available for registered users. Use --cookies-from-browser or --cookies " +
				"for the authentication.", want: refusal.ErrSignIn,
		},
		{
			msg: "Please sign in. Use --cookies-from-browser or --cookies for the authentication.", want: refusal.ErrSignIn,
		},
	}

	for _, tt := range tests {
		msg, _ := lastError(tt.msg)

		got := failureKind(msg)
		if tt.want == nil {
			require.NoError(t, got, tt.msg)

			continue
		}

		require.ErrorIs(t, got, tt.want, tt.msg)
	}
}
