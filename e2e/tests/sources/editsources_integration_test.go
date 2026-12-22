// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

//go:build e2e

package sources_test

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"slices"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/e2e/fake/youtubetest"
	"github.com/nicholas-fedor/gofi/e2e/fixture"
	"github.com/nicholas-fedor/gofi/e2e/harness"
	"github.com/nicholas-fedor/gofi/e2e/setup"
	"github.com/nicholas-fedor/gofi/e2e/suite"
	"github.com/nicholas-fedor/gofi/e2e/terminal"
)

// startYouTubeSources starts gofi over the default library and a YouTube source with no account,
// added through the fake yt-dlp.
//
// It opens the Sources view with the cursor on the YouTube card. A Brave profile in the sandbox's
// XDG config home makes Brave a browser found on the computer.
//
// Parameters:
//   - t: the test.
//
// Returns:
//   - *harness.TUI: the running gofi.
func startYouTubeSources(t *testing.T) *harness.TUI {
	t.Helper()

	yt, err := youtubetest.New()
	if errors.Is(err, fixture.ErrNoFFmpeg) {
		t.Skip("ffmpeg is not installed")
	}

	require.NoError(t, err)
	t.Cleanup(yt.Close)

	tui := harness.Start(t, harness.Options{
		Setup: func(ctx context.Context, sb *harness.Sandbox) error {
			profile := filepath.Join(sb.Root, "config", "BraveSoftware", "Brave-Browser", "Default")

			err := os.MkdirAll(profile, 0o700)
			if err != nil {
				return err
			}

			err = os.WriteFile(filepath.Join(profile, "Preferences"), []byte("{}"), 0o600)
			if err != nil {
				return err
			}

			err = setup.SeedLibrary(ctx, sb, fixture.DefaultLibrary())
			if err != nil {
				return err
			}

			return setup.AddYouTube(ctx, sb)
		},
		Binary: suite.Binary, Passphrase: "", Args: nil, Env: yt.Env(), Width: suite.FullWidth, Height: suite.FullHeight, Keep: false,
	})
	tui.WaitFor(t, "Mezzanine", suite.StartTimeout)

	tui.Press(terminal.ViewSources)
	tui.WaitForFunc(t, "the YouTube card",
		suite.ContainsAll("Sources 2 configured", "╭─ YouTube ─ YouTube", "n add · e edit · t test · i in search · x remove"),
		suite.ScreenTimeout)
	tui.Press("down")

	return tui
}

// TestEditYouTubeCookies covers switching a YouTube source with no account to Brave's cookies
// through its Edit dialog:
//   - e opens it on the name.
//   - enter checks the Browser cookies row, whose browser picker starts on Brave, the one browser
//     found, and lists it first in its menu.
//   - Save switches the source, whose card then reads the cookies.
//   - the next yt-dlp run is a search and reads Brave's cookies.
func TestEditYouTubeCookies(t *testing.T) {
	t.Parallel()

	tui := startYouTubeSources(t)

	tui.Press("e")
	tui.WaitForFunc(t, "the Edit YouTube dialog", suite.ContainsAll("╭─ Edit YouTube ─", "YouTube", "Browser cookies"),
		suite.ScreenTimeout)

	tui.Press("tab", "enter")
	tui.WaitFor(t, "■ Browser cookies", suite.ScreenTimeout)

	tui.Press("tab")
	tui.WaitForFunc(t, "the browser picker", suite.ContainsAll("Brave", "← → change · enter list"), suite.ScreenTimeout)

	tui.Press("enter")
	tui.WaitForFunc(t, "the browser menu", suite.ContainsAll("│ Brave     │", "│ Firefox   │"), suite.ScreenTimeout)

	tui.Press("enter", "tab", "tab", "tab", "tab", "enter")
	tui.WaitForFunc(t, "the card with the cookies", func(screen []string) bool {
		return !terminal.Contains(screen, "Edit YouTube") && terminal.Contains(screen, "cookies from Brave")
	}, suite.ScreenTimeout)

	tui.Press("/")
	tui.Type("fake drive")
	tui.WaitForFunc(t, "the YouTube group", suite.ContainsAll("YouTube 3", youtubetest.YouTubeFirstTitle), suite.ScreenTimeout)

	runs, err := youtubetest.Runs(tui.Term().Sandbox().Home)
	require.NoError(t, err)

	search := ytdlpRun(runs, "ytsearch")
	require.NotNil(t, search, "the TUI searched through yt-dlp: %q", runs)

	at := slices.Index(search, "--cookies-from-browser")
	require.GreaterOrEqual(t, at, 0, "the search reads the browser's cookies: %q", search)
	require.Less(t, at+1, len(search))
	assert.Equal(t, "brave", search[at+1])
}

// TestRenameSource covers renaming a source through its Edit dialog:
//   - the new name replaces the old one in the dialog's Name field.
//   - Save closes the dialog.
//   - the sidebar and the card name the source by its new name.
func TestRenameSource(t *testing.T) {
	t.Parallel()

	tui := startYouTubeSources(t)

	tui.Press("e")
	tui.WaitFor(t, "YouTube", suite.ScreenTimeout)

	tui.Press("backspace", "backspace", "backspace", "backspace", "backspace", "backspace", "backspace")
	tui.Type("Tubes")
	tui.WaitFor(t, "Tubes", suite.ScreenTimeout)

	tui.Press("shift+tab", "enter")
	tui.WaitForFunc(t, "the renamed source", func(screen []string) bool {
		return !terminal.Contains(screen, "Edit YouTube") && terminal.Contains(screen, "╭─ Tubes ─ YouTube") &&
			terminal.Contains(screen, "● Tubes")
	}, suite.ScreenTimeout)

	out, err := tui.Term().Sandbox().Run(t.Context(), "", "source", "list")
	require.NoError(t, err, out)
	assert.Regexp(t, `(?m)^Tubes +youtube`, out)
}

// TestRemoveSourceButton covers the Remove button of a card:
//   - a click asks first.
//   - y removes the source.
//   - the view then lists the local files alone.
func TestRemoveSourceButton(t *testing.T) {
	t.Parallel()

	tui := startYouTubeSources(t)

	tui.ClickText("Remove")
	tui.WaitForFunc(t, "the remove dialog", suite.ContainsAll("╭─ Remove YouTube ─", "Cancel"), suite.ScreenTimeout)

	tui.Press("y")
	tui.WaitForFunc(t, "the source removed", func(screen []string) bool {
		return terminal.Contains(screen, "Sources 1 configured") && !terminal.Contains(screen, "╭─ YouTube ─")
	}, suite.ScreenTimeout)
}
