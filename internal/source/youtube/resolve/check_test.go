// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package resolve

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/e2e/fake/youtubetest"
	"github.com/nicholas-fedor/gofi/e2e/fake/ytdlptest"
	"github.com/nicholas-fedor/gofi/internal/source/youtube/browsers"
	"github.com/nicholas-fedor/gofi/internal/source/youtube/refusal"
	"github.com/nicholas-fedor/gofi/internal/source/youtube/ytdlp"
	"github.com/nicholas-fedor/gofi/internal/source/youtube/ytdlp/toolchain"
)

// resolvePrinted is what yt-dlp prints for a resolve gofi can read.
const resolvePrinted = `{"video":{"id":"` + checkVideo + `"},"format":{"format_id":"251",` +
	`"url":"https://media.googlevideo.com/videoplayback","protocol":"https"}}` + "\n"

// TestCheck covers both ways to resolve a video that work. The check reads the video through YouTube
// itself and through yt-dlp, drops both results, and records that yt-dlp works.
func TestCheck(t *testing.T) {
	t.Parallel()

	yt := ytdlptest.New(t, ytdlptest.Rule{Match: "--print", Stdout: resolvePrinted})
	resolver, api, _ := newAskResolver(t, yt, answerFiles(askedSize))

	assert.Equal(t, Checked{Asked: nil, Run: nil}, resolver.Check(t.Context()))
	assert.True(t, resolver.runner.Probe(t.Context()).Proved)

	asked := api.Requests()
	require.Len(t, asked, 2)
	assert.Equal(t, checkVideo, asked[0].VideoID)

	_, kept := resolver.fresh(checkVideo)
	assert.False(t, kept)
}

// TestCheckFailures covers a check in which a way fails. YouTube refuses the video, yt-dlp is missing,
// crashes, or prints nothing gofi reads, or the browser's cookies cannot be read.
//
// A video that is gone was answered, so neither way failed.
func TestCheckFailures(t *testing.T) {
	t.Parallel()

	crash := ytdlptest.Rule{Match: "--print", Exit: 1, Stderr: "ERROR: No video formats found!\n"}

	// tests are how YouTube and yt-dlp answer with how each way ends.
	for name, tt := range map[string]struct {
		answer func(*youtubetest.Request) any
		asked  error
		run    error
		rule   ytdlptest.Rule
	}{
		"both gone": {
			answer: refuseVideo("This video is unavailable"), rule: ytdlptest.Rule{Match: "--print", Exit: 1, Stderr: goneMessage},
		},
		"refused": {
			answer: refuseVideo("Sign in to confirm you’re not a bot"), asked: refusal.ErrBotCheck,
			rule: ytdlptest.Rule{Match: "--print", Stdout: resolvePrinted},
		},
		"yt-dlp crashes":   {answer: answerFiles(askedSize), rule: crash, run: ytdlp.ErrFailed},
		"yt-dlp is silent": {answer: answerFiles(askedSize), rule: ytdlptest.Rule{Match: ""}, run: ytdlp.ErrBadOutput},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()

			resolver, _, _ := newAskResolver(t, ytdlptest.New(t, tt.rule), tt.answer)

			found := resolver.Check(t.Context())
			require.ErrorIs(t, found.Asked, tt.asked)
			require.ErrorIs(t, found.Run, tt.run)
			assert.Equal(t, tt.run == nil, resolver.runner.Probe(t.Context()).Proved)
			assert.False(t, resolver.Unavailable(checkVideo), "a check marks no video")
		})
	}
}

// TestCheckMissing covers a check without yt-dlp, and one whose browser cookies cannot be read, which runs
// no yt-dlp.
func TestCheckMissing(t *testing.T) {
	t.Parallel()

	missing := New(offlineConfig(ytdlptest.Missing()))
	require.ErrorIs(t, missing.Check(t.Context()).Run, toolchain.ErrNoYtdlp)

	yt := ytdlptest.New(t, ytdlptest.Rule{Match: "--print", Stdout: resolvePrinted})
	cfg := offlineConfig(yt.Runner())
	cfg.Cookies = func() (ytdlp.Args, error) { return ytdlp.Args{}, browsers.ErrUnknown }

	require.ErrorIs(t, New(cfg).Check(t.Context()).Run, browsers.ErrUnknown)
	assert.Empty(t, yt.Runs(t))

	require.NoError(t, newTestResolver(yt, true).Check(t.Context()).Run)
	require.Len(t, yt.Runs(t), 1)
	assert.True(t, withCookies(yt.Runs(t)[0]))
}
