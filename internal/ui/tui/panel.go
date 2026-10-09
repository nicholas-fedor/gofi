// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package tui

import (
	"strings"

	"github.com/nicholas-fedor/gofi/internal/ui/theme"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/canvas"
)

// segment is a run of text with one style, placed in a panel border.
type segment struct {
	// style is how the text is drawn.
	style canvas.Style
	// text is the text, including any padding.
	text string
}

// rect is a rectangle of cells.
type rect struct {
	// col is the left column.
	col int
	// row is the top row.
	row int
	// width is the width in cells.
	width int
	// height is the height in cells.
	height int
}

// panelSpec describes what a panel shows in its borders.
type panelSpec struct {
	// title is the panel name, shown first in the top border.
	title string
	// count follows the title in a dimmer style, such as the number of items.
	count string
	// footer is shown at the right of the bottom border, such as the visible range.
	footer string
	// toolbar is shown after the title, such as view toggles.
	toolbar []segment
	// menus are shown at the right of the top border, such as the sort order.
	menus []segment
	// countCells is how many cells the count and the space before it keep free, even while the
	// count is shorter or empty, so the toolbar keeps its place as the count changes.
	countCells int
	// focused draws the border in the focus color.
	focused bool
}

// Border glyphs of a rounded panel.
const (
	// cornerTopLeft is the top left corner.
	cornerTopLeft = "╭"
	// cornerTopRight is the top right corner.
	cornerTopRight = "╮"
	// cornerBottomLeft is the bottom left corner.
	cornerBottomLeft = "╰"
	// cornerBottomRight is the bottom right corner.
	cornerBottomRight = "╯"
	// edgeVertical is a side of the panel.
	edgeVertical = "│"
	// toolbarDashes is the shortest rule between the title and the toolbar.
	toolbarDashes = 2
	// borderCells is how many cells the border takes across or down a panel.
	borderCells = 2
	// menuInset is how far the menus end from the right edge: the corner, one rule cell and a
	// space.
	menuInset = 3
)

// drawPanel draws a rounded panel with its title, toolbar and menus in the top border and its
// footer in the bottom border.
//
// Parameters:
//   - cv: the canvas to draw on.
//   - area: where the panel goes, including its border.
//   - spec: what the borders show.
//   - pal: the styles to draw with.
//
// Returns:
//   - rect: the area inside the border.
func drawPanel(cv *canvas.Canvas, area *rect, spec *panelSpec, pal *palette) rect {
	edgeToken := theme.Border
	if spec.focused {
		edgeToken = theme.BorderFocus
	}

	edge := pal.style(edgeToken, theme.Background, false)
	right := area.col + area.width - 1
	bottom := area.row + area.height - 1

	cv.Fill(area.col, area.row, area.width, area.height, pal.base)
	drawRule(cv, area.col, area.row, area.width, edge)
	drawRule(cv, area.col, bottom, area.width, edge)

	for row := area.row + 1; row < bottom; row++ {
		cv.Text(area.col, row, edgeVertical, edge, 1)
		cv.Text(right, row, edgeVertical, edge, 1)
	}

	cv.Text(area.col, area.row, cornerTopLeft, edge, 1)
	cv.Text(right, area.row, cornerTopRight, edge, 1)
	cv.Text(area.col, bottom, cornerBottomLeft, edge, 1)
	cv.Text(right, bottom, cornerBottomRight, edge, 1)

	drawPanelTitle(cv, area, spec, edge, pal)

	if spec.footer != "" {
		footer := " " + spec.footer + " "
		cv.Text(right-1-canvas.Width(footer), bottom, footer, pal.style(theme.TextDim, theme.Background, false), -1)
	}

	return rect{
		col: area.col + 1, row: area.row + 1, width: area.width - borderCells, height: area.height - borderCells,
	}
}

// drawPanelTitle writes the title, count, toolbar and menus into the top border.
//
// Parameters:
//   - cv: the canvas to draw on.
//   - area: the panel area.
//   - spec: what the border shows.
//   - edge: the border style, used for the rule before the toolbar.
//   - pal: the styles to draw with.
func drawPanelTitle(cv *canvas.Canvas, area *rect, spec *panelSpec, edge canvas.Style, pal *palette) {
	titleToken := theme.Text
	if spec.focused {
		titleToken = theme.Accent
	}

	col := area.col + margin

	col += cv.Text(col, area.row, " "+spec.title, pal.style(titleToken, theme.Background, true), -1)

	count := ""
	if spec.count != "" {
		count = " " + spec.count

		col += cv.Text(col, area.row, count, pal.style(theme.TextDim, theme.Background, false), -1)
	}

	col += cv.Text(col, area.row, " ", pal.base, 1)

	if len(spec.toolbar) > 0 {
		// The rule grows over the cells the count keeps free and leaves unused.
		dashes := toolbarDashes + max(spec.countCells-canvas.Width(count), 0)

		col += cv.Text(col-1, area.row, " "+strings.Repeat(glyphRule, dashes)+" ", edge, -1) - 1

		for _, seg := range spec.toolbar {
			col += cv.Text(col, area.row, seg.text, seg.style, -1)
		}

		cv.Text(col, area.row, " ", pal.base, 1)
	}

	if len(spec.menus) == 0 {
		return
	}

	start := menusCol(area, spec.menus)

	cv.Text(start-1, area.row, " ", pal.base, 1)

	for _, seg := range spec.menus {
		start += cv.Text(start, area.row, seg.text, seg.style, -1)
	}

	cv.Text(start, area.row, " ", pal.base, 1)
}

// menusCol returns the column where the menus of a panel start, so they end menuInset cells from
// its right edge.
//
// Parameters:
//   - area: the panel area.
//   - menus: the menus in the top border.
//
// Returns:
//   - int: the column of the first menu.
func menusCol(area *rect, menus []segment) int {
	width := 0
	for _, seg := range menus {
		width += canvas.Width(seg.text)
	}

	return area.col + area.width - menuInset - width
}

// drawRule draws a horizontal line of width cells.
//
// Parameters:
//   - cv: the canvas to draw on.
//   - col: the first column.
//   - row: the row.
//   - width: the length in cells.
//   - style: the line style.
func drawRule(cv *canvas.Canvas, col, row, width int, style canvas.Style) {
	for i := range width {
		cv.Text(col+i, row, glyphRule, style, 1)
	}
}
