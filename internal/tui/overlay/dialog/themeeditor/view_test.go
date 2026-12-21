// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package themeeditor

import (
	"slices"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"

	"github.com/nicholas-fedor/gofi/internal/tui/components/box"
	"github.com/nicholas-fedor/gofi/internal/tui/designtest"
	"github.com/nicholas-fedor/gofi/internal/tui/designtest/settings"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/canvas"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/keymap"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/layout"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/theme"
)

// Where the theme editor's box lies on its boards.
const (
	// editorBoardCol is the box's first column.
	editorBoardCol = 18
	// editorBoardRow is the box's top row.
	editorBoardRow = 3
	// editorBoardWidth is the boards' width.
	editorBoardWidth = 120
	// editorBoardHeight is the height of the boards' area above the player, which the editor shows
	// in the middle of.
	editorBoardHeight = 30
)

// drawnEditor draws a theme editor fitted to an area as tall as rows, as wide as a board.
//
// Parameters:
//   - t: the test.
//   - editor: the editor.
//   - rows: the area's height.
//
// Returns:
//   - *canvas.Canvas: the canvas.
func drawnEditor(t *testing.T, editor *editor, rows int) *canvas.Canvas {
	t.Helper()

	pal := designtest.Palette(t)
	cv := canvas.New(editorBoardWidth, rows, pal.Base)
	box.DrawFitted(cv, &layout.Rect{Col: 0, Row: 0, Width: editorBoardWidth, Height: rows}, editor, pal)

	return cv
}

// TestThemeEditorFits covers a window too short for the whole editor leaving out its blank rows in
// order, down to 19 rows.
//
// The order is the one above the key line, the one below the top border, the one below the token
// list, and the one below the key line. The editor then fits the shortest full layout with every
// control.
func TestThemeEditorFits(t *testing.T) {
	t.Parallel()

	board := designtest.Region(t, "settings-appearance-120x36-new-theme.txt",
		&layout.Rect{Col: editorBoardCol, Row: editorBoardRow, Width: editorWidth, Height: editorHeight})

	var dropped []int

	for _, gap := range append([]int{-1}, newBoardEditor(t, "gofi-dark").Gaps()...) {
		if gap >= 0 {
			dropped = append(dropped, gap)
		}

		rows := editorHeight - len(dropped)
		want := make([]string, 0, rows)

		for i, line := range board {
			if !slices.Contains(dropped, i) {
				want = append(want, line)
			}
		}

		lines := strings.Split(drawnEditor(t, editorBoard(t, settings.BoardAccent), rows).Plain(), "\n")
		got := make([]string, 0, rows)

		for _, line := range lines {
			got = append(got, string([]rune(line)[editorBoardCol:editorBoardCol+editorWidth]))
		}

		assert.Equal(t, want, got, "%d rows", rows)
	}

	assert.Equal(t, 19, editorHeight-len(dropped))
}

// TestThemeEditorConfirmFits covers Discard changes keeping every row over an editor that left rows
// out, in the middle of the box as it shows.
func TestThemeEditorConfirmFits(t *testing.T) {
	t.Parallel()

	editor := editorBoard(t, settings.BoardAccent)
	editor.Key(keymap.Esc, "")

	lines := strings.Split(drawnEditor(t, editor, 19).Plain(), "\n")

	assert.Contains(t, lines[6], "╭─ Discard changes ─")
	assert.Contains(t, lines[8], "gofi Dark copy · 1 colour changed") //nolint:misspell // The board spells it so.
	assert.Contains(t, lines[10], "Cancel    Discard")
	assert.Contains(t, lines[12], "╰──────")
	assert.Contains(t, lines[17], editorKeysCopy)
}

// TestThemeEditorStyles covers what the plain-text boards cannot show:
//   - the cursor row in the selection colors while the list has focus.
//   - the cursor row on the alternate surface, with its name in bold, while a field has focus.
//   - the swatches in the tokens' colors.
//   - the × of a token below the policy in the error color.
//   - the chosen appearance on the accent, underlined while the choice has focus.
//   - a focused stepper's value underlined.
func TestThemeEditorStyles(t *testing.T) {
	t.Parallel()

	pal := designtest.Palette(t)
	row := editorBoardRow + editorListRow + settings.BoardAccentRow
	nameCol := editorBoardCol + box.Inset + editorTokenInset

	hard := drawnEditor(t, editorBoard(t, settings.BoardHardAccent), editorBoardHeight)
	field := pal.Style(theme.Text, theme.SurfaceAlt, true)
	assert.Equal(t, field, hard.StyleAt(nameCol, row), "a field has focus")
	assert.Equal(t, pal.Style(theme.Error, theme.SurfaceAlt, false),
		hard.StyleAt(editorBoardCol+box.Inset+editorFailInset, row))

	swatch := hard.StyleAt(editorBoardCol+box.Inset+editorSwatchInset, row)
	assert.Equal(t, pal.Theme.Color(theme.ProgressTrack), swatch.BG, "the swatch shows the accent typed")

	listed := editorBoard(t, settings.BoardAccent)
	listed.focusOn(listControl)

	cv := drawnEditor(t, listed, editorBoardHeight)
	assert.Equal(t, pal.CursorBold, cv.StyleAt(nameCol, row))
	assert.Equal(t, pal.Cursor, cv.StyleAt(editorBoardCol+box.Inset+editorValueInset, row))

	listed.focusOn(modeControl)
	cv = drawnEditor(t, listed, editorBoardHeight)
	dark := pal.Style(theme.AccentFg, theme.Accent, true)
	dark.Underline = true
	assert.Equal(t, dark, cv.StyleAt(86, editorBoardRow+editorNameRow))

	listed.focusOn(greenControl)
	cv = drawnEditor(t, listed, editorBoardHeight)
	value := pal.Style(theme.Text, theme.SurfaceAlt, false)
	value.Underline = true
	assert.Equal(t, value, cv.StyleAt(81, editorBoardRow+editorDetailRow))
}

// TestThemeEditorTerminalCopy covers the copy of the Terminal theme:
//   - Auto is offered before Dark and Light, and chosen.
//   - the ANSI names and default show in place of hex values.
//   - a long name ends where a hex value ends.
//   - the steppers show no value for a color the terminal sets.
func TestThemeEditorTerminalCopy(t *testing.T) {
	t.Parallel()

	editor := newBoardEditor(t, theme.Terminal().ID)
	lines := strings.Split(drawnEditor(t, editor, editorBoardHeight).Plain(), "\n")
	col := editorBoardCol + box.Inset

	assert.Contains(t, lines[editorBoardRow+editorNameRow], "Appearance   Auto   Dark   Light   │")
	assert.Equal(t, "default", strings.TrimSpace(string([]rune(lines[editorBoardRow+editorListRow])[col+editorValueInset:])[:7]))

	border := []rune(lines[editorBoardRow+editorListRow+3])
	assert.Equal(t, "bright-black", string(border[col+editorValueEnd-len("bright-black"):col+editorValueEnd]))

	detail := lines[editorBoardRow+editorDetailRow]
	assert.Contains(t, detail, "R  ‹     ›   G  ‹     ›   B  ‹     ›")
}
