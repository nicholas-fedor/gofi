// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

//go:build e2e

package views_test

import (
	"context"
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/e2e/harness"
	"github.com/nicholas-fedor/gofi/e2e/suite"
	"github.com/nicholas-fedor/gofi/e2e/terminal"
)

// TestNowPlayingView covers the Now playing view over a playing album:
//   - o opens it in place of the album detail, with the track and what plays next.
//   - o closes it back to the detail.
//   - esc closes it too.
func TestNowPlayingView(t *testing.T) {
	t.Parallel()

	tui := suite.StartFull(t, "", nil)
	suite.PlayMezzanine(t, tui)

	tui.Press("o")
	tui.WaitForFunc(t, "the Now playing view",
		suite.ContainsAll("gofi › Now playing", "╭─ Now playing ─", "Format", "Source", "UP NEXT", "1  Risingson"),
		suite.ScreenTimeout)

	tui.Press("o")
	tui.WaitForFunc(t, "the album detail", suite.ContainsAll("gofi › Albums › Mezzanine", "esc back"), suite.ScreenTimeout)

	tui.Press("o")
	tui.WaitFor(t, "gofi › Now playing", suite.ScreenTimeout)
	tui.Press("esc")
	tui.WaitForFunc(t, "the album detail again", suite.ContainsAll("gofi › Albums › Mezzanine", "esc back"), suite.ScreenTimeout)
}

// TestSettingsView covers the Settings view:
//   - the settings key opens it on gofi Dark.
//   - down previews gofi Light in the whole TUI at once.
//   - esc puts gofi Dark back.
//   - esc again goes back to the section list.
//   - esc once more closes the view.
func TestSettingsView(t *testing.T) {
	t.Parallel()

	tui := suite.StartFull(t, "", nil)

	tui.Press(",")
	tui.WaitForFunc(t, "the Settings view",
		suite.ContainsAll("gofi › Settings › Appearance", "● gofi Dark", "Terminal (ANSI)", "Auto   Dark   Light"),
		suite.ScreenTimeout)

	dark := suite.BackgroundAt(t, tui, suite.PanelBlankCol, suite.PanelBlankRow)

	tui.Press("down")
	tui.WaitForFunc(t, "the gofi Light preview", func([]string) bool {
		return suite.BackgroundAt(t, tui, suite.PanelBlankCol, suite.PanelBlankRow) != dark
	}, suite.ScreenTimeout)

	tui.Press("esc")
	tui.WaitForFunc(t, "gofi Dark put back", func([]string) bool {
		return suite.BackgroundAt(t, tui, suite.PanelBlankCol, suite.PanelBlankRow) == dark
	}, suite.ScreenTimeout)

	tui.Press("esc", "esc")
	tui.WaitForFunc(t, "the albums", func(screen []string) bool {
		return terminal.Contains(screen, "╭─ Albums 3 ") && !terminal.Contains(screen, "Settings › Appearance")
	}, suite.ScreenTimeout)
}

// TestPlayFailureToast covers a track whose file was deleted after the scan.
//
// Playing its album shows an error toast over the main panel. esc dismisses the toast and leaves
// the album detail open, and esc again goes back to the albums. The music folder is not watched,
// and the test deletes the file once the startup rescan has ended, which leaves the track in the
// index.
func TestPlayFailureToast(t *testing.T) {
	t.Parallel()

	tui := suite.StartFull(t, "", func(ctx context.Context, sb *harness.Sandbox) error {
		_, err := sb.Run(ctx, "", "config", "set", "local.watch", "false")

		return err
	})

	suite.WaitLog(t, tui.Term().Sandbox(), "rescanned the music folders", suite.WatchTimeout)

	gone := filepath.Join(tui.Term().Sandbox().Music, "Massive Attack", "Mezzanine", "01 Angel.wav")
	require.NoError(t, os.Remove(gone))

	tui.Press("enter")
	tui.WaitFor(t, "gofi › Albums › Mezzanine", suite.ScreenTimeout)
	tui.Press("enter")
	tui.WaitForFunc(t, "the error toast", suite.ContainsAll("× Could not play", "Details in gofi.log"), suite.ScreenTimeout)

	tui.Press("esc")
	tui.WaitForFunc(t, "the toast dismissed", func(screen []string) bool {
		return !terminal.Contains(screen, "Could not play") && terminal.Contains(screen, "gofi › Albums › Mezzanine")
	}, suite.ScreenTimeout)

	tui.Press("esc")
	tui.WaitFor(t, "╭─ Albums 3 ", suite.ScreenTimeout)

	assert.NotContains(t, tui.Term().Text(), "Could not play", "the toast stays dismissed")
}
