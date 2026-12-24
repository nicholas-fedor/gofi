// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

//go:build e2e

package sources_test

import (
	"slices"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/e2e/fake/youtubetest"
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

	yt, tui := startYouTube(t, "--cookies-from-browser", "firefox")

	tui.Press(terminal.ViewPlaylists)
	tui.WaitForFunc(t, "gofi's own playlists", suite.ContainsAll("gofi › Playlists", "source gofi ▾"), suite.ScreenTimeout)

	tui.Press("]")
	tui.WaitForFunc(t, "the account's playlists", suite.ContainsAll("source YouTube ▾", "Watch later"), suite.ScreenTimeout)

	tui.Press("j", "j", "enter")
	tui.WaitForFunc(t, "Watch later's videos", suite.ContainsAll("Watch later", youtubetest.YouTubeFirstTitle, youtubetest.YouTubeSecondTitle),
		suite.ScreenTimeout)

	waitResolve(t, yt, youtubetest.YouTubeFirst)

	tui.Press("j")
	waitResolve(t, yt, youtubetest.YouTubeSecond)

	tui.Press("enter")
	tui.WaitForFunc(t, "the last video playing",
		func(screen []string) bool {
			return suite.ContainsAll(youtubetest.YouTubeSecondTitle)(screen) && suite.ElapsedAtLeast(time.Second, 10*time.Second)(screen)
		}, suite.ScreenTimeout)

	assert.Equal(t, []string{youtubetest.YouTubeFirst, youtubetest.YouTubeSecond}, resolvedVideos(yt), "the warmed video plays with no new resolve")
}

// resolvedVideos returns the videos gofi asked YouTube to play, without the one it checks the source with.
// gofi asks two of YouTube's apps for each video, and one of them counts.
//
// Parameters:
//   - yt: the fake YouTube.
//
// Returns:
//   - []string: the video IDs, in order.
func resolvedVideos(yt *youtubetest.Fake) []string {
	var found []string

	for _, asked := range yt.Asked() {
		played := asked.Endpoint == youtubetest.EndpointPlayer && asked.Context.Client.Name == youtubetest.OpusApp
		if played && asked.VideoID != checkedVideo {
			found = append(found, asked.VideoID)
		}
	}

	return found
}

// waitResolve waits until gofi has asked YouTube to play a video.
//
// Parameters:
//   - t: the test.
//   - yt: the fake YouTube.
//   - video: the video ID.
func waitResolve(t *testing.T, yt *youtubetest.Fake, video string) {
	t.Helper()

	require.Eventually(t, func() bool {
		return slices.Contains(resolvedVideos(yt), video)
	}, warmTimeout, 50*time.Millisecond, "%s resolved", video)
}
