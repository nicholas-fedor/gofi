// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package pane

import (
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"

	"github.com/nicholas-fedor/gofi/internal/tui/components/box"
	"github.com/nicholas-fedor/gofi/internal/tui/designtest"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/canvas"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/layout"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/theme"
)

// TestDrawPaneScrolls covers a pane too short for its lines, which scrolls so the cursor's line and
// the line below it show, and draws nothing past its last row.
func TestDrawPaneScrolls(t *testing.T) {
	t.Parallel()

	pal := designtest.Palette(t)
	lines := make([]Line, 0, 12)

	for i := range 12 {
		lines = append(lines, Line{
			Act: PressAct(nil), Label: "row " + string(rune('a'+i)), Cells: nil, Value: NoValue(), kind: lineRow,
		})
	}

	cv := canvas.New(20, 4, pal.Base)
	Draw(cv, &layout.Rect{Col: 0, Row: 0, Width: 20, Height: 4}, lines, &Look{Cursor: 9, Button: 0}, pal)

	rows := strings.Split(cv.Plain(), "\n")
	assert.Equal(t, "row h", strings.TrimSpace(rows[0]))
	assert.Equal(t, "row j", strings.TrimSpace(rows[2]), "the cursor's line")
	assert.Equal(t, "row k", strings.TrimSpace(rows[3]), "and the line below it")

	cv = canvas.New(20, 4, pal.Base)
	Draw(cv, &layout.Rect{Col: 0, Row: 0, Width: 20, Height: 4}, lines, &Look{Cursor: 11, Button: 0}, pal)
	assert.Equal(t, "row l", strings.TrimSpace(strings.Split(cv.Plain(), "\n")[3]), "the last line ends the pane")
}

// TestDrawPaneButtonsFocus covers the button in focus on the cursor's row of several buttons
// underlining its label, and a row of one button underlining nothing.
func TestDrawPaneButtonsFocus(t *testing.T) {
	t.Parallel()

	pal := designtest.Palette(t)
	plain := pal.Style(theme.Text, theme.SurfaceAlt, false)
	focused := plain
	focused.Underline = true

	cv := canvas.New(30, 1, pal.Base)
	drawPaneButtons(cv, 30, 0, []string{"One", "Two"}, &paneSpot{stop: 0, button: 1, cursor: true}, pal)

	row := cv.Render()
	assert.Equal(t, designtest.StyleCode(t, plain), designtest.StyleAt(t, row, "One"))
	assert.Equal(t, designtest.StyleCode(t, focused), designtest.StyleAt(t, row, "Two"))

	cv = canvas.New(30, 1, pal.Base)
	drawPaneButtons(cv, 30, 0, []string{"Only"}, &paneSpot{stop: 0, button: 0, cursor: true}, pal)
	assert.Equal(t, designtest.StyleCode(t, plain), designtest.StyleAt(t, cv.Render(), "Only"))
}

// TestDrawPaneValueNone covers values that draw nothing, which are no value and a cursor-only
// button away from the cursor.
func TestDrawPaneValueNone(t *testing.T) {
	t.Parallel()

	pal := designtest.Palette(t)
	line := layout.Rect{Col: 0, Row: 0, Width: 20, Height: 1}

	for _, value := range []Value{NoValue(), CursorButtonValue(box.RemoveCopy), {Kind: ValueKind(99)}} {
		cv := canvas.New(20, 1, pal.Base)
		assert.Equal(t, 20, drawPaneValue(cv, &line, &value, &paneSpot{stop: 0, button: 0, cursor: false}, pal))
		assert.Empty(t, strings.TrimSpace(cv.Plain()))
	}
}
