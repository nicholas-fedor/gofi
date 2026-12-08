// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package menu

import (
	"github.com/nicholas-fedor/gofi/internal/tui/components/paging"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/canvas"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/layout"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/style"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/theme"
)

// Picker is the open menu of a picker field, such as the browser picker of Add YouTube: its
// entries, the cursor, and the zones its clicks hit.
type Picker struct {
	// BoxTag is the zone a click on the menu's box hits, between and around its entries.
	BoxTag any
	// ItemTag returns the zone a click on the entry at index hits.
	ItemTag func(index int) any
	// Names are the entries' names, from the top.
	Names []string
	// Dimmed reports for each entry whether it shows in text-dim, such as a browser not found.
	Dimmed []bool
	// Cursor is the position of the highlighted entry.
	Cursor int
}

// DrawPicker draws a picker's open menu in the add source menu's style. The box is 4 cells wider
// than its widest entry. Its names start 2 cells in, at the column of the picker's text, which
// is one cell into its fill. The cursor's entry shows in the selection colors. The menu hangs
// from the row below the picker and opens above it when area has no room below. When it has room
// on neither side, it keeps to area and shows the entries around the cursor if area is too short
// for them all. Each entry takes the clicks on it with its ItemTag, and the box takes the clicks
// between them with BoxTag.
//
// Parameters:
//   - cv: the canvas to draw on.
//   - area: what the menu keeps to, such as the dialog area.
//   - fill: the picker's fill.
//   - rows: the entries, the cursor and the zones the clicks hit.
//   - pal: the styles to draw with.
func DrawPicker(cv *canvas.Canvas, area, fill *layout.Rect, rows *Picker, pal *style.Palette) {
	menuRows := make([]Row, 0, len(rows.Names))

	for i, name := range rows.Names {
		paint := pal.Style(theme.Text, theme.Surface, false)
		if i < len(rows.Dimmed) && rows.Dimmed[i] {
			paint = pal.Style(theme.TextDim, theme.Surface, false)
		}

		menuRows = append(menuRows, Row{
			Mark: "", Name: name, Label: "", MarkStyle: paint, NameStyle: paint, LabelStyle: paint,
		})
	}

	box := pickerBox(area, fill, content(menuRows, 0)+PlainChrome, len(menuRows))
	shown := box.Height - style.BorderCells

	if shown <= 0 {
		return
	}

	edge, surface := pal.Style(theme.BorderFocus, theme.Surface, false), pal.Style(theme.Text, theme.Surface, false)
	style.DrawRoundBox(cv, &box, edge, surface)
	cv.Mark(box.Col, box.Row, box.Width, box.Height, rows.BoxTag)

	first := paging.Scrolled(0, rows.Cursor, shown, len(menuRows))

	for line := range shown {
		index := first + line
		row := menuRows[index]

		if index == rows.Cursor {
			row.Highlight(pal)

			selected := pal.Style(theme.SelectionFg, theme.SelectionBg, false)
			cv.Fill(box.Col+1, box.Row+1+line, box.Width-style.BorderCells, 1, selected)
		}

		DrawRow(cv, &box, box.Row+1+line, &row, PlainInset)
		cv.Mark(box.Col+1, box.Row+1+line, box.Width-style.BorderCells, 1, rows.ItemTag(index))
	}
}

// pickerBox returns where a field's menu goes, one cell left of the field's fill:
//   - from the row below the field when area has room for every entry there.
//   - else ending on the row above it when area has room there.
//   - else as low as area lets it, cut to area's height.
//
// Parameters:
//   - area: what the menu keeps to.
//   - fill: the field's fill.
//   - width: the menu's width, borders included.
//   - entries: how many entries it lists.
//
// Returns:
//   - layout.Rect: the menu's box, borders included.
func pickerBox(area, fill *layout.Rect, width, entries int) layout.Rect {
	height := min(entries+style.BorderCells, area.Height)
	bottom := area.Row + area.Height
	col := max(min(fill.Col-1, area.Col+area.Width-width), area.Col)

	row := fill.Row + 1

	switch {
	case row+height <= bottom:
		// The menu hangs below the field.
	case fill.Row-height >= area.Row:
		row = fill.Row - height
	default:
		row = max(bottom-height, area.Row)
	}

	return layout.Rect{Col: col, Row: row, Width: width, Height: height}
}
