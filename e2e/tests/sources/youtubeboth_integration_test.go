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

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/e2e/fake/googletest"
	"github.com/nicholas-fedor/gofi/e2e/fake/youtubetest"
	"github.com/nicholas-fedor/gofi/e2e/fixture"
	"github.com/nicholas-fedor/gofi/e2e/harness"
	"github.com/nicholas-fedor/gofi/e2e/setup"
	"github.com/nicholas-fedor/gofi/e2e/suite"
	"github.com/nicholas-fedor/gofi/e2e/terminal"
	"github.com/nicholas-fedor/gofi/internal/e2eenv"
)

const (
	// clientShown is the start of the client ID, which its field shows.
	clientShown = "123-fake"
	// secretShown is how many dots of the masked client secret show before the caret in its field,
	// which the secret is too long for.
	secretShown = 20
)

// TestYouTubeBoth covers a YouTube source with browser cookies and a Google account together. It is
// added with "gofi source add youtube --cookies-from-browser firefox --google" against a fake
// Google that GOFI_E2E_GOOGLE names.
//
// The Playlists view lists Liked Music, Liked Videos, and the user's own playlist through the Data
// API. It lists Watch later and History through the cookies, without listing the account's
// playlists through yt-dlp.
//
// Opening Watch later lists its videos through yt-dlp with the browser's cookies. It warms the
// first video through a resolve without them, since the video plays without cookies.
func TestYouTubeBoth(t *testing.T) {
	t.Parallel()

	yt, err := youtubetest.New()
	if errors.Is(err, fixture.ErrNoFFmpeg) {
		t.Skip("ffmpeg is not installed")
	}

	require.NoError(t, err)
	t.Cleanup(yt.Close)

	fake := googletest.New(t, &googletest.Options{Channel: "nick", Playlists: 1, Items: 3})

	tui := harness.Start(t, harness.Options{
		Setup: func(ctx context.Context, sb *harness.Sandbox) error {
			seedErr := setup.SeedLibrary(ctx, sb, fixture.DefaultLibrary())
			if seedErr != nil {
				return seedErr
			}

			return setup.AddYouTubeGoogle(ctx, sb, suite.Passphrase, googletest.ClientID, googletest.ClientSecret,
				"--cookies-from-browser", "firefox")
		},
		Binary: suite.Binary, Passphrase: suite.Passphrase, Args: nil, Env: append(yt.Env(), e2eenv.GoogleEnv+"="+fake.URL()),
		Width: suite.FullWidth, Height: suite.FullHeight, Keep: false,
	})
	tui.WaitFor(t, "Mezzanine", suite.StartTimeout)

	tui.Press(terminal.ViewPlaylists)
	tui.WaitForFunc(t, "gofi's own playlists", suite.ContainsAll("gofi › Playlists", "source gofi ▾"), suite.ScreenTimeout)

	tui.Press("]")
	tui.WaitForFunc(t, "the account's playlists through both ways", suite.ContainsAll(
		"source YouTube ▾", "Playlists 5", "Liked Music", "Liked Videos", "Watch later", "History", "Playlist 0",
	), suite.ScreenTimeout)
	tui.Snapshot("youtube-both-playlists")

	assert.Contains(t, fake.Calls(), "GET /youtube/v3/playlists", "the Data API listed the playlists")

	tui.Press("j", "j", "enter")
	tui.WaitForFunc(t, "Watch later's videos", suite.ContainsAll("Watch later", youtubetest.YouTubeFirstTitle, youtubetest.YouTubeSecondTitle),
		suite.ScreenTimeout)

	runs, err := youtubetest.Runs(tui.Term().Sandbox().Home)
	require.NoError(t, err)
	assert.Nil(t, ytdlpRun(runs, "feed/playlists"), "the account's playlists list through the API: %q", runs)

	watchLater := ytdlpRun(runs, "list="+youtubetest.YouTubeWatchLater)
	require.NotNil(t, watchLater, "Watch later listed through yt-dlp: %q", runs)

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
		assert.Equal(t, "firefox", run[at+1], "%q", run)

		joined := strings.Join(run, " ")
		for _, secret := range []string{googletest.ClientSecret, googletest.RefreshToken, googletest.AccessPrefix} {
			assert.NotContains(t, joined, secret, "no run passes a Google secret")
		}
	}

	log := tui.Term().Sandbox().Log()
	for _, secret := range []string{googletest.ClientSecret, googletest.RefreshToken, googletest.AccessPrefix} {
		assert.NotContains(t, log, secret, "no Google secret reaches the log")
	}
}

// TestEditYouTubeGoogleOn covers turning the Google account on through the Edit dialog of a YouTube
// source that reads Firefox's cookies, against the fake Google that GOFI_E2E_GOOGLE names:
//   - space checks the Google account row beside the cookies.
//   - the client goes into its fields.
//   - Save asks for the passphrase of the secrets file, which was still locked after the start.
//   - the dialog then opens again with the row checked.
//   - Save asks Google for a code, and its approval saves the edit.
//   - the card then shows both ways and offers Sign in.
//
// The log contains no Google secret.
func TestEditYouTubeGoogleOn(t *testing.T) {
	t.Parallel()

	yt, err := youtubetest.New()
	if errors.Is(err, fixture.ErrNoFFmpeg) {
		t.Skip("ffmpeg is not installed")
	}

	require.NoError(t, err)
	t.Cleanup(yt.Close)

	fake := googletest.New(t, &googletest.Options{Channel: "nick", Playlists: 1, Items: 3})

	tui := harness.Start(t, harness.Options{
		Setup: func(ctx context.Context, sb *harness.Sandbox) error {
			seedErr := setup.SeedLibrary(ctx, sb, fixture.DefaultLibrary())
			if seedErr != nil {
				return seedErr
			}

			seedErr = sb.InitSecrets(ctx, suite.Passphrase)
			if seedErr != nil {
				return seedErr
			}

			return setup.AddYouTube(ctx, sb, "--cookies-from-browser", "firefox")
		},
		Binary: suite.Binary, Passphrase: "", Args: nil, Env: append(yt.Env(), e2eenv.GoogleEnv+"="+fake.URL()),
		Width: suite.FullWidth, Height: suite.FullHeight, Keep: false,
	})
	tui.WaitFor(t, "Mezzanine", suite.StartTimeout)

	tui.Press(terminal.ViewSources)
	tui.WaitForFunc(t, "the YouTube card", suite.ContainsAll("Sources 2 configured", "╭─ YouTube ─ YouTube",
		"youtube.com · cookies from Firefox · in search"), suite.ScreenTimeout)

	tui.Press("down", "e")
	tui.WaitForFunc(t, "the Edit YouTube dialog", suite.ContainsAll("╭─ Edit YouTube ─", "YouTube", "■ Browser cookies",
		"□ Google account"), suite.ScreenTimeout)

	tui.Press("tab", "tab", "tab", "tab", "space")
	tui.WaitFor(t, "■ Google account", suite.ScreenTimeout)

	tui.Press("tab")
	typeClient(t, tui)
	tui.Answer(t, suite.SecretsPrompt, suite.Passphrase)

	// The first dialog shows the typed client until the secrets file is open. A new dialog with empty
	// client fields then takes its place, and typing before that is lost.
	reopened := suite.ContainsAll("╭─ Edit YouTube ─", "■ Browser cookies", "■ Google account")
	tui.WaitForFunc(t, "the Edit YouTube dialog again", func(screen []string) bool {
		return reopened(screen) && !terminal.Contains(screen, clientShown)
	}, suite.StartTimeout)
	tui.Snapshot("edit-youtube-google-on")

	typeClient(t, tui)
	tui.WaitForFunc(t, "the source with both ways", func(screen []string) bool {
		return !terminal.Contains(screen, "Edit YouTube") &&
			terminal.Contains(screen, "youtube.com · cookies from Firefox · Google account · nick") &&
			terminal.Contains(screen, "Test    Sign in    Edit    Remove")
	}, suite.StartTimeout)
	tui.Snapshot("edit-youtube-both")

	assert.Contains(t, fake.Calls(), "POST /device/code", "the edit signed in through the device flow")

	log := tui.Term().Sandbox().Log()
	for _, secret := range []string{googletest.ClientSecret, googletest.RefreshToken, googletest.AccessPrefix} {
		assert.NotContains(t, log, secret, "no Google secret reaches the log")
	}
}

// typeClient types the fake Google's OAuth client into the Edit YouTube dialog, whose focus is in
// the Client ID field. Then it presses enter in the Client secret field, which saves the edit.
//
// Parameters:
//   - t: the test.
//   - tui: the running gofi.
func typeClient(t *testing.T, tui *harness.TUI) {
	t.Helper()

	tui.Type(googletest.ClientID)
	tui.Press("tab")
	tui.Type(googletest.ClientSecret)
	tui.WaitFor(t, strings.Repeat("•", secretShown), suite.ScreenTimeout)
	tui.Press("enter")
}
