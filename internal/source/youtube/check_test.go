// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package youtube

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/e2e/fake/googletest"
	"github.com/nicholas-fedor/gofi/e2e/fake/youtubetest"
	"github.com/nicholas-fedor/gofi/e2e/fake/ytdlptest"
	"github.com/nicholas-fedor/gofi/internal/catalog"
	"github.com/nicholas-fedor/gofi/internal/source/youtube/browsers"
	"github.com/nicholas-fedor/gofi/internal/source/youtube/refusal"
	"github.com/nicholas-fedor/gofi/internal/source/youtube/ytdlp"
	"github.com/nicholas-fedor/gofi/internal/source/youtube/ytdlp/toolchain"
)

// playedSize is how many bytes the audio of a video has that the fake of YouTube plays.
const playedSize = 4 << 10

// checkedSource returns a source of an anonymous viewer whose YouTube plays every video, or refuses it.
//
// Parameters:
//   - t: the test.
//   - runner: runs yt-dlp.
//   - refusal: YouTube's reason to refuse a video, or "" to play it.
//
// Returns:
//   - *service: the source.
func checkedSource(t *testing.T, runner *ytdlp.Runner, refusal string) *service {
	t.Helper()

	return newAnsweredSource(t, runner, playingAPI(t, refusal), youtubetest.NewMedia(t, make([]byte, playedSize)))
}

// playingAPI returns a fake of YouTube itself that plays every video, or refuses it.
//
// Parameters:
//   - t: the test.
//   - refusal: YouTube's reason to refuse a video, or "" to play it.
//
// Returns:
//   - *youtubetest.API: the fake.
func playingAPI(t *testing.T, refusal string) *youtubetest.API {
	t.Helper()

	return youtubetest.NewAPI(t, func(asked *youtubetest.Request) any {
		if asked.Endpoint != youtubetest.EndpointPlayer {
			return nil
		}

		if refusal != "" {
			return youtubetest.RefusedPage("ERROR", refusal)
		}

		video := youtubetest.Video{ID: asked.VideoID, Title: "Night Drive", Seconds: 19}
		address := "https://rr1---sn-fake.googlevideo.com/videoplayback"

		return youtubetest.PlayerPage(&video, youtubetest.AudioFormat(251, youtubetest.OpusType, address, playedSize))
	})
}

// TestVerify covers the full check of a source with no account:
//   - it works when either YouTube itself or yt-dlp finds a video's audio, and says which.
//   - a failed way is a limit, but a yt-dlp that is not installed is none.
//   - it fails when neither way works.
func TestVerify(t *testing.T) {
	t.Parallel()

	working := workingRules(t)
	crashing := []ytdlptest.Rule{working[0], {Match: "--print", Exit: 1, Stderr: "ERROR: No video formats found!\n"}}
	resolving := "resolve jNQXAC9IVRw: yt-dlp: No video formats found!"

	// tests are the computer's yt-dlp and YouTube's refusal with what the check finds.
	for name, tt := range map[string]struct {
		runner  *ytdlp.Runner
		limits  error
		fails   error
		refusal string
		summary string
	}{
		"both work": {runner: ytdlptest.New(t, working...).Runner(), summary: "yt-dlp 2026.08.19"},
		"no yt-dlp": {runner: ytdlptest.Missing(), summary: "no yt-dlp"},
		"yt-dlp fails": {
			runner: ytdlptest.New(t, crashing...).Runner(), limits: ytdlp.ErrFailed,
			summary: "yt-dlp 2026.08.19 failed: " + resolving,
		},
		"yt-dlp alone": {
			runner: ytdlptest.New(t, working...).Runner(), refusal: "Not here", limits: assert.AnError,
			summary: "only through yt-dlp 2026.08.19",
		},
		"neither": {runner: ytdlptest.New(t, crashing...).Runner(), refusal: "Not here", fails: ytdlp.ErrFailed},
		"refused, without yt-dlp": {
			runner: ytdlptest.Missing(), refusal: "Not here", fails: toolchain.ErrNoYtdlp,
		},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()

			found, err := checkedSource(t, tt.runner, tt.refusal).verify(t.Context())
			require.ErrorIs(t, err, tt.fails)

			if tt.fails != nil {
				assert.Zero(t, found)

				return
			}

			assert.Equal(t, tt.summary, found.summary("2026.08.19"))

			switch {
			case tt.limits == nil:
				require.NoError(t, found.limits())
			case tt.refusal != "":
				require.ErrorContains(t, found.limits(), tt.refusal)
			default:
				require.ErrorIs(t, found.limits(), tt.limits)
			}
		})
	}
}

// TestVerifyCookies covers the full check of a source that reads browser cookies. It fails when yt-dlp
// does, even though YouTube itself plays videos.
func TestVerifyCookies(t *testing.T) {
	t.Parallel()

	src := checkedSource(t, ytdlptest.Missing(), "")
	src.login.Cookies = &browsers.Cookies{Browser: "firefox", Profile: "work"}

	_, err := src.verify(t.Context())
	require.ErrorIs(t, err, toolchain.ErrNoYtdlp)
}

// TestAnswers covers the check of a source as gofi starts:
//   - it runs no yt-dlp while YouTube itself plays a video, installed or not.
//   - yt-dlp resolves the video when YouTube refuses it.
//   - it fails when neither way works, and for browser cookies without yt-dlp.
func TestAnswers(t *testing.T) {
	t.Parallel()

	working := workingRules(t)
	firefox := &browsers.Cookies{Browser: "firefox", Profile: ""}

	// tests are the computer's yt-dlp and YouTube's refusal with how the check ends.
	for name, tt := range map[string]struct {
		cookies *browsers.Cookies
		fails   error
		rules   []ytdlptest.Rule
		refusal string
		runs    int
		missing bool
	}{
		"YouTube plays":          {rules: working},
		"without yt-dlp":         {missing: true},
		"YouTube refuses":        {rules: working, refusal: "Not here", runs: 1},
		"refused without yt-dlp": {missing: true, refusal: "Not here", fails: toolchain.ErrNoYtdlp},
		"cookies without yt-dlp": {missing: true, cookies: firefox, fails: toolchain.ErrNoYtdlp},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()

			yt := ytdlptest.New(t, tt.rules...)

			runner := yt.Runner()
			if tt.missing {
				runner = ytdlptest.Missing()
			}

			src := checkedSource(t, runner, tt.refusal)
			src.login.Cookies = tt.cookies

			require.ErrorIs(t, src.answers(t.Context()), tt.fails)
			assert.Len(t, yt.Runs(t), tt.runs)
		})
	}
}

// TestAnswersCookies covers the start-up check of a source with browser cookies, which lists the account's
// playlists through yt-dlp. gofi keeps them for the Playlists view. The check fails when the listing does.
func TestAnswersCookies(t *testing.T) {
	t.Parallel()

	listing := ytdlptest.Rule{Match: "feed/playlists", Cat: fixturePath(t, "feed.json")}
	refused := ytdlptest.Rule{Match: "feed/playlists", Exit: 1, Stderr: "ERROR: Sign in to confirm you're not a bot\n"}
	firefox := &browsers.Cookies{Browser: "firefox", Profile: ""}

	yt := ytdlptest.New(t, listing)
	src := checkedSource(t, yt.Runner(), "")
	src.login.Cookies = firefox

	require.NoError(t, src.answers(t.Context()))

	_, err := src.Playlists(t.Context(), catalog.PlaylistQuery{Limit: 1, Sort: catalog.PlaylistSourceOrder})
	require.NoError(t, err)
	assert.Len(t, yt.Runs(t), 1, "the view shows the listing of the check")

	src = checkedSource(t, ytdlptest.New(t, refused).Runner(), "")
	src.login.Cookies = firefox

	require.ErrorIs(t, src.answers(t.Context()), refusal.ErrBotCheck)
}

// TestAnswersBoth covers the start-up check of a source with browser cookies and a Google account on a
// computer without yt-dlp. It fails, although the Google account lists its playlists.
func TestAnswersBoth(t *testing.T) {
	t.Parallel()

	src := newGoogleSource(t, ytdlptest.New(t), googletest.New(t, &googletest.Options{Channel: "nick", Playlists: 1}))
	src.runner = ytdlptest.Missing()
	src.login.Cookies = &browsers.Cookies{Browser: "firefox", Profile: ""}

	require.ErrorIs(t, src.answers(t.Context()), toolchain.ErrNoYtdlp)
}
