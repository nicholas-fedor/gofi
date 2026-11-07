// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

//go:build e2e

package e2e_test

import (
	"context"
	"image/color"
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/e2e/harness"
	"github.com/nicholas-fedor/gofi/e2e/terminal"
)

// Cells of the full layout the cover tests read.
const (
	// panelBlankCol is a column inside the main panel that the Settings view leaves blank.
	panelBlankCol = 60
	// panelBlankRow is a row inside the main panel that the Settings view leaves blank.
	panelBlankRow = 25
)

// backgroundAt returns the background of a cell, failing the test when the cell is off screen.
func backgroundAt(t *testing.T, tui *harness.TUI, x, y int) color.Color {
	t.Helper()

	cell, ok := tui.Cell(x, y)
	require.True(t, ok, "cell %d,%d is on screen", x, y)

	return cell.Bg
}

// TestNowPlayingView covers the Now playing view over a playing album:
//   - o opens it in place of the album detail, with the track and what plays next.
//   - o closes it back to the detail.
//   - esc closes it too.
func TestNowPlayingView(t *testing.T) {
	t.Parallel()

	tui := startFull(t, "", nil)
	playMezzanine(t, tui)

	tui.Press("o")
	tui.WaitForFunc(t, "the Now playing view",
		containsAll("gofi › Now playing", "╭─ Now playing ─", "Format", "Source", "UP NEXT", "1  Risingson"),
		screenTimeout)

	tui.Press("o")
	tui.WaitForFunc(t, "the album detail", containsAll("gofi › Albums › Mezzanine", "esc back"), screenTimeout)

	tui.Press("o")
	tui.WaitFor(t, "gofi › Now playing", screenTimeout)
	tui.Press("esc")
	tui.WaitForFunc(t, "the album detail again", containsAll("gofi › Albums › Mezzanine", "esc back"), screenTimeout)
}

// TestSettingsView covers the Settings view:
//   - the settings key opens it on gofi Dark.
//   - down previews gofi Light in the whole TUI at once.
//   - esc puts gofi Dark back.
//   - esc again goes back to the section list.
//   - esc once more closes the view.
func TestSettingsView(t *testing.T) {
	t.Parallel()

	tui := startFull(t, "", nil)

	tui.Press(",")
	tui.WaitForFunc(t, "the Settings view",
		containsAll("gofi › Settings › Appearance", "● gofi Dark", "Terminal (ANSI)", "Auto   Dark   Light"),
		screenTimeout)

	dark := backgroundAt(t, tui, panelBlankCol, panelBlankRow)

	tui.Press("down")
	tui.WaitForFunc(t, "the gofi Light preview", func([]string) bool {
		return backgroundAt(t, tui, panelBlankCol, panelBlankRow) != dark
	}, screenTimeout)

	tui.Press("esc")
	tui.WaitForFunc(t, "gofi Dark put back", func([]string) bool {
		return backgroundAt(t, tui, panelBlankCol, panelBlankRow) == dark
	}, screenTimeout)

	tui.Press("esc", "esc")
	tui.WaitForFunc(t, "the albums", func(screen []string) bool {
		return terminal.Contains(screen, "╭─ Albums 3 ") && !terminal.Contains(screen, "Settings › Appearance")
	}, screenTimeout)
}

// TestPlayFailureToast covers a track whose file went away after the scan. Playing its album
// shows an error toast over the main panel. esc dismisses the toast while the album detail stays
// open, and esc again goes back to the albums. The music folder is not watched. The file goes
// once the startup rescan has ended, so the index still holds the track.
func TestPlayFailureToast(t *testing.T) {
	t.Parallel()

	tui := startFull(t, "", func(ctx context.Context, sb *harness.Sandbox) error {
		_, err := sb.Run(ctx, "", "config", "set", "local.watch", "false")

		return err
	})

	waitLog(t, tui.Sandbox(), "rescanned the music folders", watchTimeout)

	gone := filepath.Join(tui.Sandbox().Music, "Massive Attack", "Mezzanine", "01 Angel.wav")
	require.NoError(t, os.Remove(gone))

	tui.Press("enter")
	tui.WaitFor(t, "gofi › Albums › Mezzanine", screenTimeout)
	tui.Press("enter")
	tui.WaitForFunc(t, "the error toast", containsAll("× Could not play", "Details in gofi.log"), screenTimeout)

	tui.Press("esc")
	tui.WaitForFunc(t, "the toast dismissed", func(screen []string) bool {
		return !terminal.Contains(screen, "Could not play") && terminal.Contains(screen, "gofi › Albums › Mezzanine")
	}, screenTimeout)

	tui.Press("esc")
	tui.WaitFor(t, "╭─ Albums 3 ", screenTimeout)

	assert.NotContains(t, tui.Text(), "Could not play", "the toast stays dismissed")
}
