// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package addto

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

// TestDrawAddTo covers the Add to playlist menu drawn under the row its view marked, with its rows
// from the row's title.
//
// The rule and the row that creates a playlist are in text-dim, and the cursor's row is in the
// selection colors. The box and each row have a zone.
func TestDrawAddTo(t *testing.T) {
	t.Parallel()

	pal := designtest.Palette(t)
	addTo := Menu{entries: ownEntries([]string{"Late Night", "Road Trip 2026"}...), cursor: 1, open: true}

	cv := canvas.New(30, 12, pal.Base)
	table.MarkCursor(cv, 4, 1)
	addTo.Draw(cv, &layout.Rect{Col: 0, Row: 0, Width: 30, Height: 12}, pal)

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

	for _, tag := range []any{menuBoxZone{}, menuItemZone{index: 0}, menuItemZone{index: 1}, menuItemZone{index: 2}} {
		assert.True(t, tags[tag], "%+v", tag)
	}
}

// TestDrawAddToPlaces covers where the menu goes.
//
// It goes over the row when the panel has no room under it. It goes at the panel's top when the
// view marked no row. It is cut to a short panel's room, and goes nowhere in a panel too small for
// it.
func TestDrawAddToPlaces(t *testing.T) {
	t.Parallel()

	pal := designtest.Palette(t)
	addTo := Menu{entries: ownEntries([]string{"Late Night"}...), cursor: 0, open: true}
	panel := layout.Rect{Col: 0, Row: 0, Width: 30, Height: 10}

	cv := canvas.New(30, 10, pal.Base)
	table.MarkCursor(cv, 4, 8)
	addTo.Draw(cv, &panel, pal)

	rows := strings.Split(cv.Plain(), "\n")
	assert.Contains(t, rows[3], "╭─ Add to playlist ─╮", "the menu goes over a row near the bottom")
	assert.Contains(t, rows[7], "╰")

	cv = canvas.New(30, 10, pal.Base)
	addTo.Draw(cv, &panel, pal)
	assert.Contains(t, strings.Split(cv.Plain(), "\n")[1], "╭─ Add to playlist ─╮", "with no row, from the top")

	long := Menu{entries: ownEntries([]string{"A", "B", "C", "D", "E", "F", "G"}...), cursor: 6, open: true}
	cv = canvas.New(30, 10, pal.Base)
	long.Draw(cv, &panel, pal)
	assert.Contains(t, cv.Plain(), "│ G", "a short panel shows the rows around the cursor")
	assert.NotContains(t, cv.Plain(), "│ A ")

	cv = canvas.New(6, 4, pal.Base)
	addTo.Draw(cv, &layout.Rect{Col: 0, Row: 0, Width: 6, Height: 4}, pal)
	assert.Equal(t, strings.Repeat(" ", 6), strings.Split(cv.Plain(), "\n")[1], "no room draws nothing")
}

// ownEntries returns the entries of a menu of gofi's own playlists, which are one for each name and
// then the row that creates one.
//
// Parameters:
//   - names: the playlists' names.
//
// Returns:
//   - []entry: the entries.
func ownEntries(names ...string) []entry {
	entries := make([]entry, 0, len(names)+1)
	for _, name := range names {
		entries = append(entries, entry{name: name, ref: "", kind: addOwn})
	}

	return append(entries, entry{name: NewPlaylistCopy, ref: "", kind: newOwn})
}

// TestLines covers the lines of a menu with a server's playlists. gofi's own come first, then the
// server's heading, and then the server's, with the rows that create a playlist apart.
//
// The cursor's line is its entry's, or the last line while it rests on a row that creates a
// playlist.
func TestLines(t *testing.T) {
	t.Parallel()

	addTo := Menu{entries: []entry{
		{name: "Late Night", ref: "", kind: addOwn},
		{name: "Focus", ref: "pl-03", kind: addServer},
		{name: "Running", ref: "pl-09", kind: addServer},
		{name: NewPlaylistCopy, ref: "", kind: newOwn},
		{name: newOnCopy + "Navidrome", ref: "", kind: newServer},
	}}

	listed, made := addTo.lines()
	assert.Equal(t, []int{0, headingLine, 1, 2}, listed)
	assert.Equal(t, []int{3, 4}, made)

	assert.Equal(t, 2, cursorLine(listed, 1))
	assert.Equal(t, 3, cursorLine(listed, 4), "a row that creates a playlist shows the last line")
	assert.Equal(t, -1, cursorLine(nil, 0))
}
