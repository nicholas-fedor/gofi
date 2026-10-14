// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

//go:build e2e

package e2e_test

import (
	"context"
	"errors"
	"slices"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/internal/e2e"
	"github.com/nicholas-fedor/gofi/internal/sources/youtube/google"
	"github.com/nicholas-fedor/gofi/internal/sources/youtube/google/googletest"
)

// TestYouTubeBoth covers a YouTube source with browser cookies and a Google account together,
// added with gofi source add youtube --cookies-from-browser firefox --google against a fake
// Google that GOFI_E2E_GOOGLE names: the Playlists view lists Liked Music, Liked Videos and the
// user's own playlist through the Data API, and Watch later and History through the cookies,
// without listing the account's playlists through yt-dlp. Opening Watch later lists its videos
// through yt-dlp with the browser's cookies. No secret reaches the log or a run's arguments.
func TestYouTubeBoth(t *testing.T) {
	t.Parallel()

	yt, err := e2e.NewYouTube()
	if errors.Is(err, e2e.ErrNoFFmpeg) {
		t.Skip("ffmpeg is not installed")
	}

	require.NoError(t, err)
	t.Cleanup(yt.Close)

	fake := googletest.New(t, &googletest.Options{Channel: "nick", Playlists: 1, Items: 3})

	tui := e2e.Start(t, e2e.Options{
		Setup: func(ctx context.Context, sb *e2e.Sandbox) error {
			seedErr := e2e.SeedLibrary(ctx, sb, e2e.DefaultLibrary())
			if seedErr != nil {
				return seedErr
			}

			return e2e.AddYouTubeGoogle(ctx, sb, passphrase, googletest.ClientID, googletest.ClientSecret,
				"--cookies-from-browser", "firefox")
		},
		Binary: binary, Passphrase: passphrase, Args: nil, Env: append(yt.Env(), google.BaseEnv+"="+fake.URL()),
		Width: fullWidth, Height: fullHeight, Keep: false,
	})
	tui.WaitFor(t, "Mezzanine", startTimeout)

	tui.Press("7")
	tui.WaitForFunc(t, "gofi's own playlists", containsAll("gofi › Playlists", "source gofi ▾"), screenTimeout)

	tui.Press("]")
	tui.WaitForFunc(t, "the account's playlists through both ways", containsAll(
		"source YouTube ▾", "Playlists 5", "Liked Music", "Liked Videos", "Watch later", "History", "Playlist 0",
	), screenTimeout)
	tui.Snapshot("youtube-both-playlists")

	assert.Contains(t, fake.Calls(), "GET /youtube/v3/playlists", "the Data API listed the playlists")

	tui.Press("j", "j", "enter")
	tui.WaitForFunc(t, "Watch later's videos", containsAll("Watch later", e2e.YouTubeFirstTitle, e2e.YouTubeSecondTitle),
		screenTimeout)

	runs, err := e2e.YtdlpRuns(tui.Sandbox())
	require.NoError(t, err)
	assert.Nil(t, ytdlpRun(runs, "feed/playlists"), "the account's playlists list through the API: %q", runs)

	watchLater := ytdlpRun(runs, "list="+e2e.YouTubeWatchLater)
	require.NotNil(t, watchLater, "Watch later listed through yt-dlp: %q", runs)

	for _, run := range runs {
		if slices.Contains(run, "--version") {
			continue
		}

		at := slices.Index(run, "--cookies-from-browser")
		require.GreaterOrEqual(t, at, 0, "every run reaching YouTube reads the browser's session: %q", run)
		assert.Equal(t, "firefox", run[at+1], "%q", run)

		joined := strings.Join(run, " ")
		for _, secret := range []string{googletest.ClientSecret, googletest.RefreshToken, googletest.AccessPrefix} {
			assert.NotContains(t, joined, secret, "no run passes a Google secret")
		}
	}

	log := tui.Sandbox().Log()
	for _, secret := range []string{googletest.ClientSecret, googletest.RefreshToken, googletest.AccessPrefix} {
		assert.NotContains(t, log, secret, "no Google secret reaches the log")
	}
}
