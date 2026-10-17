// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package tui

import (
	"slices"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/internal/ui/theme"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/canvas"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/designtest"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/keymap"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/layout"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/widget/dialog"
)

// Where the theme editor's box lies on its boards.
const (
	// editorBoardCol is the box's first column.
	editorBoardCol = 18
	// editorBoardRow is the box's top row.
	editorBoardRow = 3
	// editorBoardWidth is the boards' width.
	editorBoardWidth = 120
	// editorBoardHeight is the height of the boards' area above the player, which the editor
	// shows in the middle of.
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
func drawnEditor(t *testing.T, editor *themeEditor, rows int) *canvas.Canvas {
	t.Helper()

	pal := designtest.Palette(t)
	cv := canvas.New(editorBoardWidth, rows, pal.Base)
	dialog.DrawFitted(cv, &layout.Rect{Col: 0, Row: 0, Width: editorBoardWidth, Height: rows}, editor, pal)

	return cv
}

// TestThemeEditorFits covers a window too short for the whole editor leaving out its blank rows
// in order, the one above the key line, the one below the top border, the one below the token
// list and the one below the key line, down to 19 rows, so it fits the shortest full layout
// with every control.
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

		lines := strings.Split(drawnEditor(t, editorBoard(t, boardAccent), rows).Plain(), "\n")
		got := make([]string, 0, rows)

		for _, line := range lines {
			got = append(got, string([]rune(line)[editorBoardCol:editorBoardCol+editorWidth]))
		}

		assert.Equal(t, want, got, "%d rows", rows)
	}

	assert.Equal(t, 19, editorHeight-len(dropped))
}

// TestThemeEditorConfirmFits covers Discard changes keeping every row over an editor that left
// rows out, in the middle of the box as it shows.
func TestThemeEditorConfirmFits(t *testing.T) {
	t.Parallel()

	editor := editorBoard(t, boardAccent)
	editor.Key(keymap.Esc, "")

	lines := strings.Split(drawnEditor(t, editor, 19).Plain(), "\n")

	assert.Contains(t, lines[6], "╭─ Discard changes ─")
	assert.Contains(t, lines[8], "gofi Dark copy · 1 colour changed") //nolint:misspell // The board spells it so.
	assert.Contains(t, lines[10], "Cancel    Discard")
	assert.Contains(t, lines[12], "╰──────")
	assert.Contains(t, lines[17], editorKeysCopy)
}

// TestThemeEditorStyles covers what the plain-text boards cannot show: the cursor row in the
// selection colors while the list has focus and on the alternate surface with its name in bold
// while a field has it, the swatches in the tokens' colors, the × of a token below the policy in
// the error color, the chosen appearance on the accent and underlined while the choice has
// focus, and a focused stepper's value underlined.
func TestThemeEditorStyles(t *testing.T) {
	t.Parallel()

	pal := designtest.Palette(t)
	row := editorBoardRow + editorListRow + boardAccentRow
	nameCol := editorBoardCol + dialog.Inset + editorTokenInset

	hard := drawnEditor(t, editorBoard(t, boardHardAccent), editorBoardHeight)
	field := pal.Style(theme.Text, theme.SurfaceAlt, true)
	assert.Equal(t, field, hard.StyleAt(nameCol, row), "a field has focus")
	assert.Equal(t, pal.Style(theme.Error, theme.SurfaceAlt, false),
		hard.StyleAt(editorBoardCol+dialog.Inset+editorFailInset, row))

	swatch := hard.StyleAt(editorBoardCol+dialog.Inset+editorSwatchInset, row)
	assert.Equal(t, pal.Theme.Color(theme.ProgressTrack), swatch.BG, "the swatch shows the accent typed")

	listed := editorBoard(t, boardAccent)
	listed.focusOn(editorListControl)

	cv := drawnEditor(t, listed, editorBoardHeight)
	assert.Equal(t, pal.CursorBold, cv.StyleAt(nameCol, row))
	assert.Equal(t, pal.Cursor, cv.StyleAt(editorBoardCol+dialog.Inset+editorValueInset, row))

	listed.focusOn(editorModeControl)
	cv = drawnEditor(t, listed, editorBoardHeight)
	dark := pal.Style(theme.AccentFg, theme.Accent, true)
	dark.Underline = true
	assert.Equal(t, dark, cv.StyleAt(86, editorBoardRow+editorNameRow))

	listed.focusOn(editorGreenControl)
	cv = drawnEditor(t, listed, editorBoardHeight)
	value := pal.Style(theme.Text, theme.SurfaceAlt, false)
	value.Underline = true
	assert.Equal(t, value, cv.StyleAt(81, editorBoardRow+editorDetailRow))
}

// TestThemeEditorTerminalCopy covers the copy of the Terminal theme: Auto offered before Dark and
// Light and chosen, the ANSI names and default in place of hex values, a long name ending where
// a hex value ends, and steppers with no value for a color the terminal sets.
func TestThemeEditorTerminalCopy(t *testing.T) {
	t.Parallel()

	editor := newBoardEditor(t, theme.TerminalID)
	lines := strings.Split(drawnEditor(t, editor, editorBoardHeight).Plain(), "\n")
	col := editorBoardCol + dialog.Inset

	assert.Contains(t, lines[editorBoardRow+editorNameRow], "Appearance   Auto   Dark   Light   │")
	assert.Equal(t, "default", strings.TrimSpace(string([]rune(lines[editorBoardRow+editorListRow])[col+editorValueInset:])[:7]))

	border := []rune(lines[editorBoardRow+editorListRow+3])
	assert.Equal(t, "bright-black", string(border[col+editorValueEnd-len("bright-black"):col+editorValueEnd]))

	detail := lines[editorBoardRow+editorDetailRow]
	assert.Contains(t, detail, "R  ‹     ›   G  ‹     ›   B  ‹     ›")
}

// TestThemeEditorZones covers the editor's controls taking clicks through the model: a token
// row moves the cursor, an arrow nudges, Cancel closes an editor with no changes, and the zones
// reach the editor while it holds the mouse.
func TestThemeEditorZones(t *testing.T) {
	t.Parallel()

	rig := editorRig(t, &fakeThemeKeeper{})
	rig.send(t, keyRune('n'))

	editor := openedEditor(t, rig)
	require.True(t, rig.model.view.flowTakes(themeEditorZone{control: 0, item: 0}))

	assert.Nil(t, themeEditorZone{control: editorListControl, item: boardAccentRow}.click(rig.model))
	assert.Equal(t, theme.Accent, editor.token())

	themeEditorZone{control: editorRedControl, item: 1}.click(rig.model)
	assert.Equal(t, "#62E0EE", editor.values[theme.Accent])

	themeEditorZone{control: editorRedControl, item: -1}.click(rig.model)
	themeEditorZone{control: editorCancelControl, item: 0}.click(rig.model)
	assert.Nil(t, rig.model.view.dialog, "back to the colors it opened with, Cancel closes at once")
	assert.Nil(t, themeEditorZone{control: editorCancelControl, item: 0}.click(rig.model))
}
