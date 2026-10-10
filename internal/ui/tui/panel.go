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
	// background is the token of the panel's background, such as [theme.Background] for the main
	// panel or [theme.Surface] for the sidebar.
	background theme.Token
	// toolbar is shown after the title, such as view toggles.
	toolbar []segment
	// menus are shown at the right of the top border, such as the sort order.
	menus []segment
	// countCells is how many cells the count and the space before it keep free, even while the
	// count is shorter or empty, so the toolbar keeps its place as the count changes.
	countCells int
	// dashes is the shortest rule between the count and the toolbar, in cells.
	dashes int
	// focused draws the border in the focus color, unless the palette is blurred.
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
	// borderCells is how many cells the border takes across or down a panel.
	borderCells = 2
	// menuInset is how far the menus end from the right edge: the corner, one rule cell and a
	// space.
	menuInset = 3
)

// drawPanel draws a rounded panel with its title, toolbar and menus in the top border and its
// footer in the bottom border. A focused panel draws its border in the focus color and its title
// in the accent, unless the palette is blurred.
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
	if spec.focused && !pal.blurred {
		edgeToken = theme.BorderFocus
	}

	edge := pal.style(edgeToken, spec.background, false)
	right := area.col + area.width - 1
	bottom := area.row + area.height - 1

	drawRoundBox(cv, area, edge, pal.style(theme.Text, spec.background, false))
	drawPanelTitle(cv, area, spec, edge, pal)

	if spec.footer != "" {
		footer := " " + spec.footer + " "
		cv.Text(right-1-canvas.Width(footer), bottom, footer, pal.style(theme.TextDim, spec.background, false), -1)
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
	// The focused panel's title takes the accent color, and the others are muted.
	titleToken := theme.TextMuted
	if spec.focused && !pal.blurred {
		titleToken = theme.Accent
	}

	blank := pal.style(theme.Text, spec.background, false)
	col := area.col + margin

	col += cv.Text(col, area.row, " "+spec.title, pal.style(titleToken, spec.background, true), -1)

	if spec.count != "" {
		col += cv.Text(col, area.row, " "+spec.count, pal.style(theme.TextDim, spec.background, false), -1)
	}

	col += cv.Text(col, area.row, " ", blank, 1)

	if len(spec.toolbar) > 0 {
		cv.Text(col-1, area.row, " "+strings.Repeat(glyphRule, toolbarDashes(spec))+" ", edge, -1)

		col = toolbarCol(area, spec)

		for _, seg := range spec.toolbar {
			col += cv.Text(col, area.row, seg.text, seg.style, -1)
		}

		cv.Text(col, area.row, " ", blank, 1)
	}

	if len(spec.menus) == 0 {
		return
	}

	start := menusCol(area, spec.menus)

	cv.Text(start-1, area.row, " ", blank, 1)

	for _, seg := range spec.menus {
		start += cv.Text(start, area.row, seg.text, seg.style, -1)
	}

	cv.Text(start, area.row, " ", blank, 1)
}

// toolbarCol returns the column where the toolbar of a panel starts: past the title, the count,
// the space after them and the rule that follows.
//
// Parameters:
//   - area: the panel area.
//   - spec: what the borders show.
//
// Returns:
//   - int: the column of the toolbar's first segment.
func toolbarCol(area *rect, spec *panelSpec) int {
	col := area.col + margin + canvas.Width(" "+spec.title) + 1
	if spec.count != "" {
		col += canvas.Width(" " + spec.count)
	}

	return col + toolbarDashes(spec) + 1
}

// toolbarDashes returns the length of the rule between a panel's count and its toolbar, which
// grows over the cells the count keeps free and leaves unused.
//
// Parameters:
//   - spec: what the borders show.
//
// Returns:
//   - int: the rule's length in cells.
func toolbarDashes(spec *panelSpec) int {
	count := 0
	if spec.count != "" {
		count = canvas.Width(" " + spec.count)
	}

	return spec.dashes + max(spec.countCells-count, 0)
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
	return area.col + area.width - menuInset - menusWidth(menus)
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

// drawRoundBox draws a rounded box filled with one style, such as a panel or the source menu.
//
// Parameters:
//   - cv: the canvas to draw on.
//   - box: where the box goes, including its border.
//   - edge: the style of the border.
//   - fill: the style of the cells inside.
func drawRoundBox(cv *canvas.Canvas, box *rect, edge, fill canvas.Style) {
	right, bottom := box.col+box.width-1, box.row+box.height-1

	cv.Fill(box.col, box.row, box.width, box.height, fill)
	drawRule(cv, box.col, box.row, box.width, edge)
	drawRule(cv, box.col, bottom, box.width, edge)

	for row := box.row + 1; row < bottom; row++ {
		cv.Text(box.col, row, edgeVertical, edge, 1)
		cv.Text(right, row, edgeVertical, edge, 1)
	}

	cv.Text(box.col, box.row, cornerTopLeft, edge, 1)
	cv.Text(right, box.row, cornerTopRight, edge, 1)
	cv.Text(box.col, bottom, cornerBottomLeft, edge, 1)
	cv.Text(right, bottom, cornerBottomRight, edge, 1)
}
