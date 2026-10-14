// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package tui

import (
	"github.com/nicholas-fedor/gofi/internal/ui/theme"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/canvas"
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
func drawPickerMenu(cv *canvas.Canvas, area, fill *rect, rows *pickerRows, pal *palette) {
	menuRows := make([]menuRow, 0, len(rows.names))

	for i, name := range rows.names {
		style := pal.style(theme.Text, theme.Surface, false)
		if i < len(rows.dimmed) && rows.dimmed[i] {
			style = pal.style(theme.TextDim, theme.Surface, false)
		}

		menuRows = append(menuRows, menuRow{
			mark: "", name: name, label: "", markStyle: style, nameStyle: style, labelStyle: style,
		})
	}

	box := fieldMenuBox(area, fill, menuContent(menuRows, 0)+sortChrome, len(menuRows))
	shown := box.height - borderCells

	if shown <= 0 {
		return
	}

	edge, surface := pal.style(theme.BorderFocus, theme.Surface, false), pal.style(theme.Text, theme.Surface, false)
	drawRoundBox(cv, &box, edge, surface)
	cv.Mark(box.col, box.row, box.width, box.height, formZone{index: youtubeMenuControl})

	first := scrolled(0, rows.cursor, shown, len(menuRows))

	for line := range shown {
		index := first + line
		row := menuRows[index]

		if index == rows.cursor {
			row.highlight(pal)

			selected := pal.style(theme.SelectionFg, theme.SelectionBg, false)
			cv.Fill(box.col+1, box.row+1+line, box.width-borderCells, 1, selected)
		}

		drawMenuRow(cv, &box, box.row+1+line, &row, sortNameInset)
		cv.Mark(box.col+1, box.row+1+line, box.width-borderCells, 1, formZone{index: youtubeMenuItems + index})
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
//   - rect: the menu's box, borders included.
func fieldMenuBox(area, fill *rect, width, entries int) rect {
	height := min(entries+borderCells, area.height)
	bottom := area.row + area.height
	col := max(min(fill.col-1, area.col+area.width-width), area.col)

	row := fill.row + 1

	switch {
	case row+height <= bottom:
		// The menu hangs below the field.
	case fill.row-height >= area.row:
		row = fill.row - height
	default:
		row = max(bottom-height, area.row)
	}

	return rect{col: col, row: row, width: width, height: height}
}
