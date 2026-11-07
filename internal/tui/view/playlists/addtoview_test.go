// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package playlists

import (
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"

	"github.com/nicholas-fedor/gofi/internal/tui/components/table"
	"github.com/nicholas-fedor/gofi/internal/tui/designtest"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/canvas"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/layout"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/theme"
)

// menuBox is the tag the tests give the menu's box.
const menuBox = "box"

// menuZones returns the tags the tests give the menu: "box" for its box and each row's index for
// the row.
func menuZones() *MenuZones {
	return &MenuZones{Box: menuBox, Item: func(index int) any { return index }}
}

// TestDrawAddTo covers the Add to playlist menu drawn under the row its view marked, with its rows
// from the row's title. The rule and the row that creates a playlist are in text-dim, and the
// cursor's row is in the selection colors. The box and each row have a zone.
func TestDrawAddTo(t *testing.T) {
	t.Parallel()

	pal := designtest.Palette(t)
	addTo := AddTo{names: []string{"Late Night", "Road Trip 2026"}, cursor: 1, open: true}

	cv := canvas.New(30, 12, pal.Base)
	table.MarkCursor(cv, 4, 1)
	DrawAddTo(cv, &layout.Rect{Col: 0, Row: 0, Width: 30, Height: 12}, &addTo, menuZones(), pal)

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

	tags := map[any]bool{}
	for _, zone := range cv.Zones() {
		tags[zone.Tag] = true
	}

	for _, tag := range []any{menuBox, 0, 1, 2} {
		assert.True(t, tags[tag], "%+v", tag)
	}
}

// TestDrawAddToPlaces covers where the menu goes. It goes over the row when the panel holds no
// room under it. It goes at the panel's top when the view marked no row, as the Now playing view
// does. It is cut to a short panel's room, and goes nowhere in a panel too small for it.
func TestDrawAddToPlaces(t *testing.T) {
	t.Parallel()

	pal := designtest.Palette(t)
	addTo := AddTo{names: []string{"Late Night"}, cursor: 0, open: true}
	panel := layout.Rect{Col: 0, Row: 0, Width: 30, Height: 10}

	cv := canvas.New(30, 10, pal.Base)
	table.MarkCursor(cv, 4, 8)
	DrawAddTo(cv, &panel, &addTo, menuZones(), pal)

	rows := strings.Split(cv.Plain(), "\n")
	assert.Contains(t, rows[3], "╭─ Add to playlist ─╮", "the menu goes over a row near the bottom")
	assert.Contains(t, rows[7], "╰")

	cv = canvas.New(30, 10, pal.Base)
	DrawAddTo(cv, &panel, &addTo, menuZones(), pal)
	assert.Contains(t, strings.Split(cv.Plain(), "\n")[1], "╭─ Add to playlist ─╮", "with no row, from the top")

	long := AddTo{names: []string{"A", "B", "C", "D", "E", "F", "G"}, cursor: 6, open: true}
	cv = canvas.New(30, 10, pal.Base)
	DrawAddTo(cv, &panel, &long, menuZones(), pal)
	assert.Contains(t, cv.Plain(), "│ G", "a short panel shows the rows around the cursor")
	assert.NotContains(t, cv.Plain(), "│ A ")

	cv = canvas.New(6, 4, pal.Base)
	DrawAddTo(cv, &layout.Rect{Col: 0, Row: 0, Width: 6, Height: 4}, &addTo, menuZones(), pal)
	assert.Equal(t, strings.Repeat(" ", 6), strings.Split(cv.Plain(), "\n")[1], "no room draws nothing")
}
