// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package tui

import (
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"

	"github.com/nicholas-fedor/gofi/internal/ui/theme"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/canvas"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/designtest"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/layout"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/widget/form"
)

// TestWelcomeDrawFolders covers a second folder growing the dialog by two rows, with add folder
// beside the last folder and the line under the folder in focus.
func TestWelcomeDrawFolders(t *testing.T) {
	t.Parallel()

	w := welcomeBoard(t)
	w.folders = append(w.folders, form.NewInput("/mnt/nas/music"))
	w.focus = form.Focus{At: 1, Count: len(w.controls())}

	pal := designtest.Palette(t)
	cv := canvas.New(120, 30, pal.Base)
	area := layout.Rect{Col: 0, Row: 0, Width: 120, Height: 30}

	w.Draw(cv, &area, pal)

	rows := strings.Split(cv.Plain(), "\n")

	assert.True(t, strings.HasPrefix(rows[4], strings.Repeat(" ", 22)+"╭─ Welcome to gofi ─"), rows[4])
	assert.Contains(t, rows[9], "~/Music ")
	assert.NotContains(t, rows[9], addFolderCopy)
	assert.Contains(t, rows[11], "/mnt/nas/music▏")
	assert.Contains(t, rows[11], addFolderCopy)
	assert.Contains(t, rows[12], "▔▔▔▔")
	assert.Contains(t, rows[13], "8,412 audio files found")
	assert.True(t, strings.HasPrefix(rows[24], strings.Repeat(" ", 22)+"╰"), "the dialog is 21 rows tall")
}

// TestWelcomeDrawFocus covers the look of the controls in focus and of the picked appearance:
// the theme picker and a focused button underlined, and the picked appearance in the accent
// fill.
func TestWelcomeDrawFocus(t *testing.T) {
	t.Parallel()

	w := welcomeBoard(t)
	w.pick.mode = appearanceDark

	pal := designtest.Palette(t)
	area := layout.Rect{Col: 0, Row: 0, Width: 120, Height: 30}

	for _, tt := range []struct {
		control welcomeControl
		col     int
		row     int
		want    canvas.Style
	}{
		{control: welcomeTheme, col: 29, row: 18, want: underlined(pal.Style(theme.Accent, theme.Surface, true))},
		{control: welcomeNavidrome, col: 44, row: 15, want: underlined(pal.Style(theme.Text, theme.SurfaceAlt, false))},
		{control: welcomeAddFolder, col: 75, row: 10, want: underlined(pal.Style(theme.Accent, theme.Surface, false))},
		{control: welcomeStart, col: 83, row: 21, want: underlined(pal.Style(theme.AccentFg, theme.Accent, true))},
	} {
		for i, each := range w.controls() {
			if each == tt.control {
				w.focus.At = i
			}
		}

		cv := canvas.New(120, 30, pal.Base)
		w.Draw(cv, &area, pal)

		assert.Equal(t, tt.want, cv.StyleAt(tt.col, tt.row), "control %d", tt.control)
		assert.Equal(t, pal.Style(theme.AccentFg, theme.Accent, true), cv.StyleAt(51, 18), "Dark is picked")
	}
}

// underlined returns style with its text underlined, as a control in focus draws it.
func underlined(paint canvas.Style) canvas.Style {
	paint.Underline = true

	return paint
}
