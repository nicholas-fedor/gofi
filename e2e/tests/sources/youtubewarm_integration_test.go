// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

//go:build e2e

package sources_test

import (
	"context"
	"errors"
	"slices"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/e2e/fake/youtubetest"
	"github.com/nicholas-fedor/gofi/e2e/fixture"
	"github.com/nicholas-fedor/gofi/e2e/harness"
	"github.com/nicholas-fedor/gofi/e2e/setup"
	"github.com/nicholas-fedor/gofi/e2e/suite"
	"github.com/nicholas-fedor/gofi/e2e/terminal"
)

// warmTimeout bounds waiting for the warm of the row under the cursor, which starts once the row
// has rested 400 ms.
const warmTimeout = 10 * time.Second

// TestYouTubeWarm covers a YouTube playlist's videos warming before they play:
//   - opening Watch later resolves its first video.
//   - moving the cursor to its last video resolves that one once the cursor rests on it.
//   - enter then plays it with no new resolve, since its format is in memory.
func TestYouTubeWarm(t *testing.T) {
	t.Parallel()

	yt, err := youtubetest.New()
	if errors.Is(err, fixture.ErrNoFFmpeg) {
		t.Skip("ffmpeg is not installed")
	}

	require.NoError(t, err)
	t.Cleanup(yt.Close)

	tui := harness.Start(t, harness.Options{
		Setup: func(ctx context.Context, sb *harness.Sandbox) error {
			seedErr := setup.SeedLibrary(ctx, sb, fixture.DefaultLibrary())
			if seedErr != nil {
				return seedErr
			}

			return setup.AddYouTube(ctx, sb, "--cookies-from-browser", "firefox")
		},
		Binary: suite.Binary, Passphrase: "", Args: nil, Env: yt.Env(), Width: suite.FullWidth, Height: suite.FullHeight, Keep: false,
	})
	tui.WaitFor(t, "Mezzanine", suite.StartTimeout)

	tui.Press(terminal.ViewPlaylists)
	tui.WaitForFunc(t, "gofi's own playlists", suite.ContainsAll("gofi › Playlists", "source gofi ▾"), suite.ScreenTimeout)

	tui.Press("]")
	tui.WaitForFunc(t, "the account's playlists", suite.ContainsAll("source YouTube ▾", "Watch later"), suite.ScreenTimeout)

	tui.Press("j", "j", "enter")
	tui.WaitForFunc(t, "Watch later's videos", suite.ContainsAll("Watch later", youtubetest.YouTubeFirstTitle, youtubetest.YouTubeSecondTitle),
		suite.ScreenTimeout)

	waitResolve(t, tui.Term().Sandbox(), youtubetest.YouTubeFirst)

	tui.Press("j")
	waitResolve(t, tui.Term().Sandbox(), youtubetest.YouTubeSecond)

	before := resolveCount(t, tui.Term().Sandbox())

	tui.Press("enter")
	tui.WaitForFunc(t, "the last video playing",
		func(screen []string) bool {
			return suite.ContainsAll(youtubetest.YouTubeSecondTitle)(screen) && suite.ElapsedAtLeast(time.Second, 10*time.Second)(screen)
		}, suite.ScreenTimeout)

	assert.Equal(t, before, resolveCount(t, tui.Term().Sandbox()), "the warmed video plays with no new resolve")
}

// waitResolve waits until yt-dlp has resolved a video for playback.
//
// Parameters:
//   - t: the test.
//   - sb: the sandbox whose runs are counted.
//   - video: the video ID.
func waitResolve(t *testing.T, sb *harness.Sandbox, video string) {
	t.Helper()

	page := "https://www.youtube.com/watch?v=" + video

	require.Eventually(t, func() bool {
		runs, err := youtubetest.Runs(sb.Home)

		return err == nil && slices.ContainsFunc(runs, func(run []string) bool {
			return resolves(run) && run[len(run)-1] == page
		})
	}, warmTimeout, 50*time.Millisecond, "%s resolved", video)
}

// resolveCount counts the runs of yt-dlp that resolved a video for playback.
//
// Parameters:
//   - t: the test.
//   - sb: the sandbox whose runs are counted.
//
// Returns:
//   - int: how many.
func resolveCount(t *testing.T, sb *harness.Sandbox) int {
	t.Helper()

	runs, err := youtubetest.Runs(sb.Home)
	require.NoError(t, err)

	count := 0

	for _, run := range runs {
		if resolves(run) {
			count++
		}
	}

	return count
}
