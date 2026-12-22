// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package menu

import (
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/internal/tui/foundations/canvas"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/layout"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/style"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/theme"
)

// menuTag is the tag the tests give a menu's box and entries.
type menuTag struct {
	// index is the entry's place, or -1 for the box.
	index int
}

// plainRows returns rows of a menu without marks or labels, in the surface's text color.
//
// Parameters:
//   - pal: the palette.
//   - names: the rows' names.
//
// Returns:
//   - []Row: the rows.
func plainRows(pal *style.Palette, names ...string) []Row {
	plain := pal.Style(theme.Text, theme.Surface, false)
	rows := make([]Row, 0, len(names))

	for _, name := range names {
		rows = append(rows, Row{Mark: "", Name: name, Label: "", MarkStyle: plain, NameStyle: plain, LabelStyle: plain})
	}

	return rows
}

// plainLayout returns the layout of a menu without marks or labels, its names under the picker.
//
// Parameters:
//   - rows: the rows.
//   - cursor: the row under the cursor.
//   - rule: the row the rule is drawn above, or 0 for none.
//
// Returns:
//   - Layout: the layout.
func plainLayout(rows []Row, cursor, rule int) Layout {
	return Layout{
		BoxTag: menuTag{index: -1}, ItemTag: func(index int) any { return menuTag{index: index} }, Rows: rows,
		Cursor: cursor, Inset: PlainInset, Chrome: PlainChrome, End: 0, LabelCells: 0, Rule: rule,
	}
}

// TestDraw covers a menu under its picker:
//   - the names under the picker's text.
//   - the cursor's entry in the selection colors with its name in bold.
//   - a rule above the rule row.
//   - the box and each entry taking clicks with their tags.
func TestDraw(t *testing.T) {
	t.Parallel()

	pal := gofiPalette(t)
	cv := canvas.New(20, 8, pal.Base)
	panel := layout.Rect{Col: 0, Row: 0, Width: 20, Height: 8}
	geometry := plainLayout(plainRows(pal, "Name", "Year", "Favorites"), 1, 2)

	Draw(cv, &panel, 4, &geometry, pal)

	assert.Equal(t, strings.Join([]string{
		"                    ",
		"  ╭───────────╮     ",
		"  │ Name      │     ",
		"  │ Year      │     ",
		"  │───────────│     ",
		"  │ Favorites │     ",
		"  ╰───────────╯     ",
		"                    ",
	}, "\n"), cv.Plain())
	assert.Equal(t, pal.Style(theme.SelectionFg, theme.SelectionBg, true), cv.StyleAt(4, 3))
	assert.Equal(t, pal.Style(theme.SelectionFg, theme.SelectionBg, false), cv.StyleAt(10, 3))
	assert.Equal(t, pal.Style(theme.Border, theme.Surface, false), cv.StyleAt(4, 4), "the rule")

	entry, ok := cv.Zones().At(6, 5)
	require.True(t, ok)
	assert.Equal(t, menuTag{index: 2}, entry.Tag, "the entry below the rule")

	edge, ok := cv.Zones().At(2, 4)
	require.True(t, ok)
	assert.Equal(t, menuTag{index: -1}, edge.Tag)
}

// TestDrawShort covers these menus:
//   - a panel too short for every entry shows the ones around the cursor.
//   - a menu with an end column ends there.
//   - a panel with no room draws nothing.
func TestDrawShort(t *testing.T) {
	t.Parallel()

	pal := gofiPalette(t)
	cv := canvas.New(20, 6, pal.Base)
	panel := layout.Rect{Col: 0, Row: 0, Width: 20, Height: 6}
	geometry := plainLayout(plainRows(pal, "One", "Two", "Three", "Four"), 3, 0)
	geometry.End = 15

	Draw(cv, &panel, 4, &geometry, pal)

	rows := strings.Split(cv.Plain(), "\n")
	assert.Equal(t, "       ╭───────╮    ", rows[1], "the right border sits on the end column")
	assert.Equal(t, "       │ Three │    ", rows[2])
	assert.Equal(t, "       │ Four  │    ", rows[3])

	none := canvas.New(20, 3, pal.Base)
	Draw(none, &layout.Rect{Col: 0, Row: 0, Width: 20, Height: 3}, 4, &geometry, pal)
	assert.Equal(t, canvas.New(20, 3, pal.Base).Plain(), none.Plain())
}

// TestDrawRow covers an entry's row:
//   - its mark two cells before its name.
//   - its label at the right.
//   - a name too long for the room the label leaves, cut short.
func TestDrawRow(t *testing.T) {
	t.Parallel()

	pal := gofiPalette(t)
	cv := canvas.New(20, 1, pal.Base)
	box := layout.Rect{Col: 0, Row: 0, Width: 20, Height: 3}
	paint := pal.Style(theme.Text, theme.Surface, false)
	row := Row{
		Mark: style.GlyphStatus, Name: "A very long server name", Label: "1,046", MarkStyle: paint, NameStyle: paint,
		LabelStyle: pal.Style(theme.TextDim, theme.Surface, false),
	}

	DrawRow(cv, &box, 0, &row, 4)

	assert.Equal(t, "  ● A very…  1,046  ", cv.Plain())
	assert.Equal(t, pal.Style(theme.TextDim, theme.Surface, false), cv.StyleAt(13, 0))
}

// TestContent covers the widest row's name and label, and the least room a label takes.
func TestContent(t *testing.T) {
	t.Parallel()

	pal := gofiPalette(t)
	rows := plainRows(pal, "Navidrome", "Plex")
	rows[1].Label = "12"

	assert.Equal(t, 9, content(rows, 0))
	assert.Equal(t, 11, content(rows, 5), "Plex, the gap and a label of five cells")
	assert.Equal(t, 0, content(nil, 0))
}

// gofiPalette returns the palette of the default built-in theme.
//
// Parameters:
//   - t: the test.
//
// Returns:
//   - *style.Palette: the palette.
func gofiPalette(t *testing.T) *style.Palette {
	t.Helper()

	themes, err := theme.Builtin()
	require.NoError(t, err)

	p := style.New(themes[0])

	return &p
}
