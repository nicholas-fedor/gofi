// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

//go:build e2e

package sources_test

import (
	"context"
	"errors"
	"slices"
	"strings"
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

// TestYouTube covers YouTube turned on headless with "gofi source add youtube". It runs through
// a fake yt-dlp on the PATH and a media server that takes the place of YouTube's:
//   - the search lists the videos and the playlist in the YouTube group.
//   - enter plays a video, which gofi fetches by byte ranges and ffmpeg decodes.
//   - shift+right seeks it through its Cues to a range partway through the file.
//   - gofi play with a youtu.be link replaces the queue with the video it names.
func TestYouTube(t *testing.T) {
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

			return setup.AddYouTube(ctx, sb)
		},
		Binary: suite.Binary, Passphrase: "", Args: nil, Env: yt.Env(), Width: suite.FullWidth, Height: suite.FullHeight, Keep: false,
	})
	tui.WaitFor(t, "Mezzanine", suite.StartTimeout)

	tui.Press("/")
	tui.Type("fake drive")
	tui.WaitForFunc(t, "the YouTube group", suite.ContainsAll("YouTube 3", "VIDEOS 2", youtubetest.YouTubeFirstTitle), suite.ScreenTimeout)

	tui.Press("enter", "enter")
	tui.WaitForFunc(t, "the video playing", suite.ElapsedAtLeast(time.Second, 5*time.Second), suite.ScreenTimeout)
	tui.WaitFor(t, youtubetest.YouTubeFirstTitle, suite.ScreenTimeout)

	tui.Press("esc", "esc", "shift+right")
	tui.WaitForFunc(t, "the position after the seek", suite.ElapsedAtLeast(31*time.Second, 40*time.Second), suite.ScreenTimeout)

	at, ok := suite.Elapsed(tui.Term().Screen())
	require.True(t, ok)

	tui.WaitForFunc(t, "the video playing on", suite.ElapsedAtLeast(at+2*time.Second, 45*time.Second), suite.ScreenTimeout)

	partway := false

	for _, header := range yt.Ranges() {
		partway = partway || (header != "" && !strings.HasPrefix(header, "bytes=0-"))
	}

	assert.True(t, partway, "the seek asked for part of the file: %v", yt.Ranges())

	out, err := tui.Term().Sandbox().Run(t.Context(), "", "play", "https://youtu.be/"+youtubetest.YouTubeSecond)
	require.NoError(t, err, out)

	tui.WaitForFunc(t, "the linked video playing",
		func(screen []string) bool {
			return suite.ContainsAll(youtubetest.YouTubeSecondTitle)(screen) && suite.ElapsedAtLeast(time.Second, 10*time.Second)(screen)
		}, suite.ScreenTimeout)

	out, err = tui.Term().Sandbox().Run(t.Context(), "", "source", "list")
	require.NoError(t, err)
	assert.Regexp(t, `^YouTube +youtube +https://www\.youtube\.com`, out)
}

// TestYouTubePlaylists covers YouTube's playlists through the fake yt-dlp:
//   - 7 opens the Playlists view on gofi's own playlists.
//   - ] moves it to the YouTube source with no account, which lists none.
//   - f there finds playlists alone.
//   - enter on the playlist found queues its videos and plays the first.
//
// The Albums view's ] never lists YouTube, which keeps no albums.
func TestYouTubePlaylists(t *testing.T) {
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

			return setup.AddYouTube(ctx, sb)
		},
		Binary: suite.Binary, Passphrase: "", Args: nil, Env: yt.Env(), Width: suite.FullWidth, Height: suite.FullHeight, Keep: false,
	})
	tui.WaitFor(t, "Mezzanine", suite.StartTimeout)

	tui.Press("]")
	tui.WaitForFunc(t, "the local files kept", suite.ContainsAll("source Local ▾", "Mezzanine"), suite.ScreenTimeout)

	tui.Press(terminal.ViewPlaylists)
	tui.WaitForFunc(t, "gofi's own playlists",
		suite.ContainsAll("gofi › Playlists", "source gofi ▾", "Favorites", "Recently played", "+ New playlist"), suite.ScreenTimeout)

	tui.Press("]")
	tui.WaitForFunc(t, "YouTube's playlists", suite.ContainsAll("source YouTube ▾", "Playlists 0", "No playlists yet"),
		suite.ScreenTimeout)

	tui.Press("f")
	tui.WaitFor(t, "YouTube · playlists", suite.ScreenTimeout)

	tui.Type("fake drive")
	tui.WaitForFunc(t, "the playlist found", suite.ContainsAll("PLAYLISTS 1", youtubetest.YouTubePlaylistTitle), suite.ScreenTimeout)

	tui.Press("enter", "enter")
	tui.WaitForFunc(t, "the playlist playing",
		func(screen []string) bool {
			return suite.ContainsAll("Queue 2", youtubetest.YouTubeFirstTitle)(screen) && suite.ElapsedAtLeast(time.Second, 10*time.Second)(screen)
		}, suite.ScreenTimeout)
}

// TestYouTubeCookies covers a YouTube source that reads a browser's YouTube session, added with
// "gofi source add youtube --cookies-from-browser firefox". Inside the running gofi:
//   - the search of the running TUI runs yt-dlp with "--cookies-from-browser firefox".
//   - the resolve of the video it plays runs without it, since the video plays without cookies.
//   - the Playlists view lists the account's Liked Music, Liked Videos, Watch later and History,
//     then its own playlist.
//
// The TUI's other runs read the cookies too, such as the listing of the playlists and the
// lookups of their thumbnails. No run's arguments hold a secret: no media URL or signature, and
// none of the options that pass a password, a cookie file or a header.
func TestYouTubeCookies(t *testing.T) {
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

	tui.Press("/")
	tui.Type("fake drive")
	tui.WaitForFunc(t, "the YouTube group", suite.ContainsAll("YouTube 3", "VIDEOS 2", youtubetest.YouTubeFirstTitle), suite.ScreenTimeout)

	tui.Press("enter", "enter")
	tui.WaitForFunc(t, "the video playing", suite.ElapsedAtLeast(time.Second, 5*time.Second), suite.ScreenTimeout)

	tui.Press("esc", "esc", terminal.ViewPlaylists)
	tui.WaitForFunc(t, "gofi's own playlists", suite.ContainsAll("gofi › Playlists", "source gofi ▾"), suite.ScreenTimeout)

	tui.Press("]")
	tui.WaitForFunc(t, "the account's playlists", suite.ContainsAll(
		"source YouTube ▾", "Playlists 5", "Liked Music", "Liked Videos", "Watch later", "History",
		youtubetest.YouTubePlaylistTitle,
	), suite.ScreenTimeout)

	runs, err := youtubetest.Runs(tui.Term().Sandbox().Home)
	require.NoError(t, err)

	search, resolve := ytdlpRun(runs, "ytsearch"), ytdlpRun(runs, `{"video":%(`)
	require.NotNil(t, search, "the TUI searched through yt-dlp: %q", runs)
	require.NotNil(t, resolve, "the TUI resolved the video through yt-dlp: %q", runs)

	for _, run := range runs {
		if slices.Contains(run, "--version") {
			continue
		}

		if resolves(run) {
			assert.NotContains(t, run, "--cookies-from-browser", "a video that plays without cookies resolves without them")

			continue
		}

		at := slices.Index(run, "--cookies-from-browser")
		require.GreaterOrEqual(t, at, 0, "every run reaching YouTube reads the browser's session: %q", run)
		require.Less(t, at+1, len(run))
		assert.Equal(t, "firefox", run[at+1], "%q", run)
		assert.Less(t, at, slices.Index(run, "--"), "the pair comes before the link: %q", run)

		for _, arg := range run {
			assert.NotContains(t, arg, "videoplayback", "no run names the media URL: %q", run)
			assert.NotContains(t, arg, "sig=", "no run names a signature: %q", run)
			assert.NotContains(t, []string{
				"--cookies", "--username", "--password", "--video-password", "--ap-password", "--add-header",
				"--netrc", "--client-certificate-key",
			}, arg, "no run passes a secret: %q", run)
		}
	}
}

// ytdlpRun returns the first run of yt-dlp whose arguments hold mark.
//
// Parameters:
//   - runs: the runs, as [youtubetest.Runs] returns them.
//   - mark: the text one of the arguments contains, such as "ytsearch".
//
// Returns:
//   - []string: the run's arguments, or nil when no run holds mark.
func ytdlpRun(runs [][]string, mark string) []string {
	for _, run := range runs {
		if slices.ContainsFunc(run, func(arg string) bool { return strings.Contains(arg, mark) }) {
			return run
		}
	}

	return nil
}

// resolves reports whether a run of yt-dlp resolves a video for playback, through gofi's media
// template.
//
// Parameters:
//   - run: the run's arguments.
//
// Returns:
//   - bool: whether it prints the media template.
func resolves(run []string) bool {
	return slices.ContainsFunc(run, func(arg string) bool { return strings.HasPrefix(arg, `{"video":%(`) })
}
