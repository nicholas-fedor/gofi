// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

//go:build e2e

package e2e_test

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/internal/e2e"
)

// TestYouTube covers YouTube turned on headless with gofi source add youtube, through a fake
// yt-dlp on the PATH and a media server that stands in for YouTube's: the search lists the
// videos and the playlist in the YouTube group, enter plays a video, which gofi fetches by byte
// ranges and ffmpeg decodes, shift+right seeks it through its Cues to a range partway through
// the file, and gofi play with a youtu.be link replaces the queue with the video it names.
func TestYouTube(t *testing.T) {
	t.Parallel()

	yt, err := e2e.NewYouTube()
	if errors.Is(err, e2e.ErrNoFFmpeg) {
		t.Skip("ffmpeg is not installed")
	}

	require.NoError(t, err)
	t.Cleanup(yt.Close)

	tui := e2e.Start(t, e2e.Options{
		Setup: func(ctx context.Context, sb *e2e.Sandbox) error {
			seedErr := e2e.SeedLibrary(ctx, sb, e2e.DefaultLibrary())
			if seedErr != nil {
				return seedErr
			}

			return e2e.AddYouTube(ctx, sb)
		},
		Binary: binary, Passphrase: "", Args: nil, Env: yt.Env(), Width: fullWidth, Height: fullHeight, Keep: false,
	})
	tui.WaitFor(t, "Mezzanine", startTimeout)

	tui.Press("/")
	tui.Type("fake drive")
	tui.WaitForFunc(t, "the YouTube group", containsAll("YouTube 3", "VIDEOS 2", e2e.YouTubeFirstTitle), screenTimeout)

	tui.Press("enter", "enter")
	tui.WaitForFunc(t, "the video playing", elapsedAtLeast(time.Second, 5*time.Second), screenTimeout)
	tui.WaitFor(t, e2e.YouTubeFirstTitle, screenTimeout)

	tui.Press("esc", "esc", "shift+right")
	tui.WaitForFunc(t, "the position after the seek", elapsedAtLeast(31*time.Second, 40*time.Second), screenTimeout)

	at, ok := elapsed(tui.Screen())
	require.True(t, ok)

	tui.WaitForFunc(t, "the video playing on", elapsedAtLeast(at+2*time.Second, 45*time.Second), screenTimeout)

	partway := false

	for _, header := range yt.Ranges() {
		partway = partway || (header != "" && !strings.HasPrefix(header, "bytes=0-"))
	}

	assert.True(t, partway, "the seek asked for part of the file: %v", yt.Ranges())

	out, err := tui.Sandbox().Run(t.Context(), "", "play", "https://youtu.be/"+e2e.YouTubeSecond)
	require.NoError(t, err, out)

	tui.WaitForFunc(t, "the linked video playing",
		func(screen []string) bool {
			return containsAll(e2e.YouTubeSecondTitle)(screen) && elapsedAtLeast(time.Second, 10*time.Second)(screen)
		}, screenTimeout)

	out, err = tui.Sandbox().Run(t.Context(), "", "source", "list")
	require.NoError(t, err)
	assert.Regexp(t, `^youtube +youtube +https://www\.youtube\.com`, out)
}

// TestYouTubePlaylists covers YouTube's playlists through the fake yt-dlp: the Albums view of a
// YouTube source with no account lists its playlists, none, in place of albums, f there finds
// playlists alone, and enter on the playlist found queues its videos and plays the first.
func TestYouTubePlaylists(t *testing.T) {
	t.Parallel()

	yt, err := e2e.NewYouTube()
	if errors.Is(err, e2e.ErrNoFFmpeg) {
		t.Skip("ffmpeg is not installed")
	}

	require.NoError(t, err)
	t.Cleanup(yt.Close)

	tui := e2e.Start(t, e2e.Options{
		Setup: func(ctx context.Context, sb *e2e.Sandbox) error {
			seedErr := e2e.SeedLibrary(ctx, sb, e2e.DefaultLibrary())
			if seedErr != nil {
				return seedErr
			}

			return e2e.AddYouTube(ctx, sb)
		},
		Binary: binary, Passphrase: "", Args: nil, Env: yt.Env(), Width: fullWidth, Height: fullHeight, Keep: false,
	})
	tui.WaitFor(t, "Mezzanine", startTimeout)

	tui.Press("]")
	tui.WaitForFunc(t, "the playlists in place of albums", containsAll("Playlists 0", "No playlists yet"), screenTimeout)

	tui.Press("f")
	tui.WaitFor(t, "YouTube · playlists", screenTimeout)

	tui.Type("fake drive")
	tui.WaitForFunc(t, "the playlist found", containsAll("PLAYLISTS 1", e2e.YouTubePlaylistTitle), screenTimeout)

	tui.Press("enter", "enter")
	tui.WaitForFunc(t, "the playlist playing",
		func(screen []string) bool {
			return containsAll("Queue 2", e2e.YouTubeFirstTitle)(screen) && elapsedAtLeast(time.Second, 10*time.Second)(screen)
		}, screenTimeout)
}
