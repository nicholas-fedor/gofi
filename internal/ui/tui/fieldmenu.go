// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package tui

import (
	"github.com/nicholas-fedor/gofi/internal/ui/theme"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/canvas"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/layout"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/paging"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/style"
)

// pickerRows are the entries of a picker's menu.
type pickerRows struct {
	// names are the entries' names, from the top.
	names []string
	// dimmed reports for each entry whether it shows in text-dim, such as a browser not found.
	dimmed []bool
	// cursor is the position of the highlighted entry.
	cursor int
}

// drawPickerMenu draws a picker's open menu in the add source menu's style: a box 4 cells wider
// than its widest entry, its names starting 2 cells in, so they line up with the picker's text
// one cell into its fill, and the cursor's entry in the selection colors. The menu hangs from the
// row below the picker, opens above it when area has no room below, and keeps to area when it has
// room on neither side, showing the entries around the cursor when area is too short for them
// all. Each entry takes the clicks on it, as the place after youtubeMenuItems in the focus order,
// and the box takes the clicks between them.
//
// Parameters:
//   - cv: the canvas to draw on.
//   - area: what the menu keeps to, such as the dialog area.
//   - fill: the picker's fill.
//   - rows: the entries and the cursor.
//   - pal: the styles to draw with.
func drawPickerMenu(cv *canvas.Canvas, area, fill *layout.Rect, rows *pickerRows, pal *style.Palette) {
	menuRows := make([]menuRow, 0, len(rows.names))

	for i, name := range rows.names {
		paint := pal.Style(theme.Text, theme.Surface, false)
		if i < len(rows.dimmed) && rows.dimmed[i] {
			paint = pal.Style(theme.TextDim, theme.Surface, false)
		}

		menuRows = append(menuRows, menuRow{
			mark: "", name: name, label: "", markStyle: paint, nameStyle: paint, labelStyle: paint,
		})
	}

	box := fieldMenuBox(area, fill, menuContent(menuRows, 0)+sortChrome, len(menuRows))
	shown := box.Height - style.BorderCells

	if shown <= 0 {
		return
	}

	edge, surface := pal.Style(theme.BorderFocus, theme.Surface, false), pal.Style(theme.Text, theme.Surface, false)
	style.DrawRoundBox(cv, &box, edge, surface)
	cv.Mark(box.Col, box.Row, box.Width, box.Height, formZone{index: youtubeMenuControl})

	first := paging.Scrolled(0, rows.cursor, shown, len(menuRows))

	for line := range shown {
		index := first + line
		row := menuRows[index]

		if index == rows.cursor {
			row.highlight(pal)

			selected := pal.Style(theme.SelectionFg, theme.SelectionBg, false)
			cv.Fill(box.Col+1, box.Row+1+line, box.Width-style.BorderCells, 1, selected)
		}

		drawMenuRow(cv, &box, box.Row+1+line, &row, sortNameInset)
		cv.Mark(box.Col+1, box.Row+1+line, box.Width-style.BorderCells, 1, formZone{index: youtubeMenuItems + index})
	}
}

// fieldMenuBox returns where a field's menu goes: one cell left of the field's fill, from the row
// below it when area has room for every entry there, else ending on the row above it when area
// has room there, else as low as area lets it, cut to area's height.
//
// Parameters:
//   - area: what the menu keeps to.
//   - fill: the field's fill.
//   - width: the menu's width, borders included.
//   - entries: how many entries it lists.
//
// Returns:
//   - layout.Rect: the menu's box, borders included.
func fieldMenuBox(area, fill *layout.Rect, width, entries int) layout.Rect {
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
