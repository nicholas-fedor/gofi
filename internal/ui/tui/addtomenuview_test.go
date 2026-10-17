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
	"github.com/nicholas-fedor/gofi/internal/ui/tui/widget/table"
)

// TestDrawAddToMenu covers the Add to playlist menu drawn under the row its view marked, its rows
// from the row's title, with the rule and the row that creates a playlist in text-dim, and the
// cursor's row in the selection colors.
func TestDrawAddToMenu(t *testing.T) {
	t.Parallel()

	pal := designtest.Palette(t)
	menu := addToMenu{names: []string{"Late Night", "Road Trip 2026"}, cursor: 1, open: true}

	cv := canvas.New(30, 12, pal.Base)
	table.MarkCursor(cv, 4, 1)
	drawAddToMenu(cv, &layout.Rect{Col: 0, Row: 0, Width: 30, Height: 12}, &menu, pal)

	assert.Equal(t, []string{
		"                              ",
		"                              ",
		"  ╭─ Add to playlist ─╮       ",
		"  │ Late Night        │       ",
		"  │ Road Trip 2026    │       ",
		"  │───────────────────│       ",
		"  │ + New playlist    │       ",
		"  ╰───────────────────╯       ",
		"                              ",
		"                              ",
		"                              ",
		"                              ",
	}, strings.Split(cv.Plain(), "\n"))

	assert.Equal(t, pal.Style(theme.SelectionFg, theme.SelectionBg, true), cv.StyleAt(4, 4))
	assert.Equal(t, pal.Style(theme.TextDim, theme.Surface, false), cv.StyleAt(4, 6))
	assert.Equal(t, pal.Style(theme.Accent, theme.Surface, true), cv.StyleAt(5, 2))
}

// TestDrawAddToMenuPlaces covers where the menu goes: over the row when the panel holds no room
// under it, at the panel's top when the view marked no row, as the Now playing view does, cut to a
// short panel's room, and nowhere in a panel too small for it.
func TestDrawAddToMenuPlaces(t *testing.T) {
	t.Parallel()

	pal := designtest.Palette(t)
	menu := addToMenu{names: []string{"Late Night"}, cursor: 0, open: true}
	panel := layout.Rect{Col: 0, Row: 0, Width: 30, Height: 10}

	cv := canvas.New(30, 10, pal.Base)
	table.MarkCursor(cv, 4, 8)
	drawAddToMenu(cv, &panel, &menu, pal)

	rows := strings.Split(cv.Plain(), "\n")
	assert.Contains(t, rows[3], "╭─ Add to playlist ─╮", "the menu goes over a row near the bottom")
	assert.Contains(t, rows[7], "╰")

	cv = canvas.New(30, 10, pal.Base)
	drawAddToMenu(cv, &panel, &menu, pal)
	assert.Contains(t, strings.Split(cv.Plain(), "\n")[1], "╭─ Add to playlist ─╮", "with no row, from the top")

	long := addToMenu{names: []string{"A", "B", "C", "D", "E", "F", "G"}, cursor: 6, open: true}
	cv = canvas.New(30, 10, pal.Base)
	drawAddToMenu(cv, &panel, &long, pal)
	assert.Contains(t, cv.Plain(), "│ G", "a short panel shows the rows around the cursor")
	assert.NotContains(t, cv.Plain(), "│ A ")

	cv = canvas.New(6, 4, pal.Base)
	drawAddToMenu(cv, &layout.Rect{Col: 0, Row: 0, Width: 6, Height: 4}, &menu, pal)
	assert.Equal(t, strings.Repeat(" ", 6), strings.Split(cv.Plain(), "\n")[1], "no room draws nothing")
}
