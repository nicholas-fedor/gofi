// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package welcome

import (
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"

	"github.com/nicholas-fedor/gofi/internal/tui/components/form"
	"github.com/nicholas-fedor/gofi/internal/tui/designtest"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/canvas"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/keymap"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/layout"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/theme"
)

// board returns the Welcome dialog the first run board shows:
//   - ~/Music counted at 8,412 audio files.
//   - gofi's theme follows the terminal, which is dark.
//   - the folder in focus.
//
// Parameters:
//   - t: the test.
//
// Returns:
//   - *firstRun: the dialog.
func board(t *testing.T) *firstRun {
	t.Helper()

	d := newRig(t).dialog
	d.Land(d.startCount()())

	return d
}

// TestWelcomeDrawFolders covers a second folder growing the dialog by two rows, with add folder
// beside the last folder and the line under the folder in focus.
func TestWelcomeDrawFolders(t *testing.T) {
	t.Parallel()

	d := board(t)
	d.folders = append(d.folders, form.NewInput("/mnt/nas/music"))
	d.focus = form.Focus{At: 1, Count: len(d.controls())}

	pal := designtest.Palette(t)
	cv := canvas.New(120, 30, pal.Base)
	area := layout.Rect{Col: 0, Row: 0, Width: 120, Height: 30}

	d.Draw(cv, &area, pal)

	rows := strings.Split(designtest.CaretPlain(cv), "\n")

	assert.True(t, strings.HasPrefix(rows[4], strings.Repeat(" ", 22)+"╭─ Welcome to gofi ─"), rows[4])
	assert.Contains(t, rows[9], "~/Music ")
	assert.NotContains(t, rows[9], addFolderCopy)
	assert.Contains(t, rows[11], "/mnt/nas/music▏")
	assert.Contains(t, rows[11], addFolderCopy)
	assert.Contains(t, rows[12], "▔▔▔▔")
	assert.Contains(t, rows[13], "8,412 audio files found")
	assert.True(t, strings.HasPrefix(rows[24], strings.Repeat(" ", 22)+"╰"), "the dialog is 21 rows tall")
}

// TestWelcomeDrawFocus covers the look of the controls in focus and of the picked appearance. The
// theme picker and a focused button are underlined, and the picked appearance is in the accent
// fill.
func TestWelcomeDrawFocus(t *testing.T) {
	t.Parallel()

	d := board(t)
	d.pick.Mode = theme.ModeDark

	pal := designtest.Palette(t)
	area := layout.Rect{Col: 0, Row: 0, Width: 120, Height: 30}

	for _, tt := range []struct {
		control control
		col     int
		row     int
		want    canvas.Style
	}{
		{control: themeControl, col: 29, row: 18, want: underlined(pal.Style(theme.Accent, theme.Surface, true))},
		{control: navidromeControl, col: 44, row: 15, want: underlined(pal.Style(theme.Text, theme.SurfaceAlt, false))},
		{control: addFolderControl, col: 75, row: 10, want: underlined(pal.Style(theme.Accent, theme.Surface, false))},
		{control: startControl, col: 83, row: 21, want: underlined(pal.Style(theme.AccentFg, theme.Accent, true))},
	} {
		for i, each := range d.controls() {
			if each == tt.control {
				d.focus.At = i
			}
		}

		cv := canvas.New(120, 30, pal.Base)
		d.Draw(cv, &area, pal)

		assert.Equal(t, tt.want, cv.StyleAt(tt.col, tt.row), "control %d", tt.control)
		assert.Equal(t, pal.Style(theme.AccentFg, theme.Accent, true), cv.StyleAt(51, 18), "Dark is picked")
	}
}

// TestDialogGapsAreBlank covers each row the dialog lists among its gaps being blank inside its
// border with a second folder and with the focus on Skip.
//
// Leaving such a row out of a short area then loses nothing.
func TestDialogGapsAreBlank(t *testing.T) {
	t.Parallel()

	twoFolders := board(t)
	twoFolders.Key(keymap.NextFocus, "")
	twoFolders.Key(keymap.Enter, "")
	twoFolders.Paste("/srv/music")
	twoFolders.Key(keymap.PrevFocus, "")
	twoFolders.Land(twoFolders.startCount()())

	onSkip := board(t)
	onSkip.Key(keymap.PrevFocus, "")
	onSkip.Key(keymap.PrevFocus, "")

	for name, shown := range map[string]*firstRun{
		"welcome": board(t), "welcome with two folders": twoFolders, "welcome on skip": onSkip,
	} {
		designtest.GapsBlank(t, name, shown)
	}
}

// underlined returns style with its text underlined.
//
// Parameters:
//   - paint: the style.
//
// Returns:
//   - canvas.Style: the underlined style.
func underlined(paint canvas.Style) canvas.Style {
	paint.Underline = true

	return paint
}
