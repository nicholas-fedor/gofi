// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package style

import (
	"strings"

	"github.com/nicholas-fedor/gofi/internal/tui/foundations/canvas"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/layout"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/theme"
)

// Segment is a run of text with one style, placed in a panel border.
type Segment struct {
	// Style is how the text is drawn.
	Style canvas.Style
	// Text is the text, including any padding.
	Text string
}

// Panel describes what a panel shows in its borders.
type Panel struct {
	// Title is the panel name, first in the top border.
	Title string
	// Count follows the title in a dimmer style, such as the number of items.
	Count string
	// Picked follows the count after a dot in the accent, such as how many rows the user picked, or
	// is "" for none.
	Picked string
	// Footer is shown at the right of the bottom border, such as the visible range.
	Footer string
	// Background is the token of the panel's background, such as [theme.Background] for the main
	// panel or [theme.Surface] for the sidebar.
	Background theme.Token
	// Toolbar is shown after the title, such as view toggles.
	Toolbar []Segment
	// Menus are shown at the right of the top border, such as the sort order.
	Menus []Segment
	// CountCells is how many cells the count and the space before it keep free, even while the
	// count is shorter or empty. The toolbar then does not move as the count changes.
	CountCells int
	// Dashes is the shortest rule between the count and the toolbar, in cells.
	Dashes int
	// Focused draws the border in the focus color, unless the palette is blurred.
	Focused bool
}

// Border glyphs of a rounded panel.
const (
	// CornerTopLeft starts the top border.
	CornerTopLeft = "╭"
	// CornerTopRight ends the top border.
	CornerTopRight = "╮"
	// CornerBottomLeft starts the bottom border.
	CornerBottomLeft = "╰"
	// CornerBottomRight ends the bottom border.
	CornerBottomRight = "╯"
	// EdgeVertical is a side of the panel.
	EdgeVertical = "│"
	// BorderCells is how many cells the border takes across or down a panel.
	BorderCells = 2
	// menuInset is how far the menus end from the right edge. It covers the corner, one rule cell,
	// and a space.
	menuInset = 3
)

// Widths of the choices and swatches the Settings view and the theme editor draw, from their
// boards.
const (
	// PillGap is the blank cells between two pills of a choice, such as Auto, Dark, and Light.
	PillGap = 1
	// SwatchCells is the width of one swatch of a theme's color.
	SwatchCells = 2
)

// countWidth returns how many cells the count and what the user picked take after the title, with
// the space before the count and the dot before the picked count.
//
// Returns:
//   - int: the cells, or 0 while the panel shows neither.
func (p *Panel) countWidth() int {
	width := 0

	if p.Count != "" {
		width += canvas.Width(" " + p.Count)
	}

	if p.Picked != "" {
		width += canvas.Width(Separator + p.Picked)
	}

	return width
}

// DrawPanel draws a rounded panel with its title, toolbar, and menus in the top border and its
// footer in the bottom border. A focused panel draws its border in the focus color and its title in
// the accent, unless the palette is blurred.
//
// Parameters:
//   - cv: the canvas to draw on.
//   - area: where the panel goes, including its border.
//   - spec: what the borders show.
//   - pal: the styles to draw with.
//
// Returns:
//   - layout.Rect: the area inside the border.
func DrawPanel(cv *canvas.Canvas, area *layout.Rect, spec *Panel, pal *Palette) layout.Rect {
	edgeToken := theme.Border
	if spec.Focused && !pal.Blurred {
		edgeToken = theme.BorderFocus
	}

	edge := pal.Style(edgeToken, spec.Background, false)
	right := area.Col + area.Width - 1
	bottom := area.Row + area.Height - 1

	DrawRoundBox(cv, area, edge, pal.Style(theme.Text, spec.Background, false))
	drawPanelTitle(cv, area, spec, edge, pal)

	if spec.Footer != "" {
		footer := " " + spec.Footer + " "
		cv.Text(right-1-canvas.Width(footer), bottom, footer, pal.Style(theme.TextDim, spec.Background, false), -1)
	}

	return Inside(area)
}

// Inside returns the inside of a panel's border, where [DrawPanel] leaves its content to go.
//
// Parameters:
//   - area: the panel, border included.
//
// Returns:
//   - layout.Rect: the inside.
func Inside(area *layout.Rect) layout.Rect {
	return layout.Rect{
		Col: area.Col + 1, Row: area.Row + 1, Width: area.Width - BorderCells, Height: area.Height - BorderCells,
	}
}

// drawPanelTitle writes the title, count, toolbar, and menus into the top border.
//
// Parameters:
//   - cv: the canvas to draw on.
//   - area: the panel area.
//   - spec: what the border shows.
//   - edge: the border style, used for the rule before the toolbar.
//   - pal: the styles to draw with.
func drawPanelTitle(cv *canvas.Canvas, area *layout.Rect, spec *Panel, edge canvas.Style, pal *Palette) {
	// The focused panel's title takes the accent color, and the others are muted.
	titleToken := theme.TextMuted
	if spec.Focused && !pal.Blurred {
		titleToken = theme.Accent
	}

	blank := pal.Style(theme.Text, spec.Background, false)
	col := area.Col + layout.Margin

	col += cv.Text(col, area.Row, " "+spec.Title, pal.Style(titleToken, spec.Background, true), -1)

	if spec.Count != "" {
		col += cv.Text(col, area.Row, " "+spec.Count, pal.Style(theme.TextDim, spec.Background, false), -1)
	}

	if spec.Picked != "" {
		col += cv.Text(col, area.Row, Separator, pal.Style(theme.TextMuted, spec.Background, false), -1)
		col += cv.Text(col, area.Row, spec.Picked, pal.Style(theme.Accent, spec.Background, false), -1)
	}

	col += cv.Text(col, area.Row, " ", blank, 1)

	if len(spec.Toolbar) > 0 {
		cv.Text(col-1, area.Row, " "+strings.Repeat(GlyphRule, toolbarDashes(spec))+" ", edge, -1)

		col = toolbarCol(area, spec)

		for _, seg := range spec.Toolbar {
			col += cv.Text(col, area.Row, seg.Text, seg.Style, -1)
		}

		cv.Text(col, area.Row, " ", blank, 1)
	}

	if len(spec.Menus) == 0 {
		return
	}

	start := MenusCol(area, spec.Menus)

	cv.Text(start-1, area.Row, " ", blank, 1)

	for _, seg := range spec.Menus {
		start += cv.Text(start, area.Row, seg.Text, seg.Style, -1)
	}

	cv.Text(start, area.Row, " ", blank, 1)
}

// TitleEnd returns the first cell of a panel's top border past its title, its count, the count of
// what the user picked, and the space after them, where a view's own toolbar may start its rule.
//
// Parameters:
//   - area: the panel area.
//   - spec: what the borders show.
//
// Returns:
//   - int: the column.
func TitleEnd(area *layout.Rect, spec *Panel) int {
	return area.Col + layout.Margin + canvas.Width(" "+spec.Title) + 1 + spec.countWidth()
}

// toolbarCol returns the column where the toolbar of a panel starts. The title, the count, the
// space after them, and the rule that follows come before it.
//
// Parameters:
//   - area: the panel area.
//   - spec: what the borders show.
//
// Returns:
//   - int: the column of the toolbar's first segment.
func toolbarCol(area *layout.Rect, spec *Panel) int {
	return TitleEnd(area, spec) + toolbarDashes(spec) + 1
}

// MarkToolbar marks the segments of a panel's toolbar, each with the tag tags gives it. A segment
// past the end of tags, or with a nil tag, gets no zone.
//
// Parameters:
//   - cv: the canvas to mark.
//   - area: the panel area.
//   - spec: what the borders show.
//   - tags: the tag of each segment.
func MarkToolbar(cv *canvas.Canvas, area *layout.Rect, spec *Panel, tags []any) {
	col := toolbarCol(area, spec)

	for i, seg := range spec.Toolbar {
		width := canvas.Width(seg.Text)

		if i < len(tags) && tags[i] != nil {
			cv.MarkHover(col, area.Row, width, 1, tags[i])
		}

		col += width
	}
}

// toolbarDashes returns the length of the rule between a panel's count and its toolbar, which grows
// over the cells the count keeps free and leaves unused.
//
// Parameters:
//   - spec: what the borders show.
//
// Returns:
//   - int: the rule's length in cells.
func toolbarDashes(spec *Panel) int {
	return spec.Dashes + max(spec.CountCells-spec.countWidth(), 0)
}

// MenusCol returns the column where the menus of a panel start, so they end 3 cells from its right
// edge.
//
// Parameters:
//   - area: the panel area.
//   - menus: the menus in the top border.
//
// Returns:
//   - int: the column of the first menu.
func MenusCol(area *layout.Rect, menus []Segment) int {
	return area.Col + area.Width - menuInset - MenusWidth(menus)
}

// MenusFit reports whether a panel's menus fit its top border. They come after its title, its
// count, its toolbar, and at least one cell of the rule, and before the 3 cells at its right edge.
//
// Parameters:
//   - area: the panel area.
//   - spec: what the borders show.
//
// Returns:
//   - bool: whether the menus fit.
func MenusFit(area *layout.Rect, spec *Panel) bool {
	end := TitleEnd(area, spec)

	if len(spec.Toolbar) > 0 {
		end = toolbarCol(area, spec) + MenusWidth(spec.Toolbar) + 1
	}

	// The menus follow a space, which follows at least one cell of the rule.
	return MenusCol(area, spec.Menus)-1 > end
}

// DrawRule draws a horizontal line of width cells.
//
// Parameters:
//   - cv: the canvas to draw on.
//   - col: the first column.
//   - row: the row.
//   - width: the length in cells.
//   - paint: the line style.
func DrawRule(cv *canvas.Canvas, col, row, width int, paint canvas.Style) {
	for i := range width {
		cv.Text(col+i, row, GlyphRule, paint, 1)
	}
}

// DrawRoundBox draws a rounded box filled with one style, such as a panel or the source menu.
//
// Parameters:
//   - cv: the canvas to draw on.
//   - box: where the box goes, including its border.
//   - edge: the style of the border.
//   - fill: the style of the cells inside.
func DrawRoundBox(cv *canvas.Canvas, box *layout.Rect, edge, fill canvas.Style) {
	right, bottom := box.Col+box.Width-1, box.Row+box.Height-1

	cv.Fill(box.Col, box.Row, box.Width, box.Height, fill)
	DrawRule(cv, box.Col, box.Row, box.Width, edge)
	DrawRule(cv, box.Col, bottom, box.Width, edge)

	for row := box.Row + 1; row < bottom; row++ {
		cv.Text(box.Col, row, EdgeVertical, edge, 1)
		cv.Text(right, row, EdgeVertical, edge, 1)
	}

	cv.Text(box.Col, box.Row, CornerTopLeft, edge, 1)
	cv.Text(right, box.Row, CornerTopRight, edge, 1)
	cv.Text(box.Col, bottom, CornerBottomLeft, edge, 1)
	cv.Text(right, bottom, CornerBottomRight, edge, 1)
}

// MenusWidth returns how many cells a panel's menus take.
//
// Parameters:
//   - menus: the menus.
//
// Returns:
//   - int: their width.
func MenusWidth(menus []Segment) int {
	width := 0
	for _, seg := range menus {
		width += canvas.Width(seg.Text)
	}

	return width
}

// FirstFit returns the first of texts narrower than room, or the last of them when none is.
//
// Parameters:
//   - texts: the candidates, widest first and at least one.
//   - room: the cells the text must stay under.
//
// Returns:
//   - string: the text.
func FirstFit(texts []string, room int) string {
	for _, text := range texts {
		if canvas.Width(text) < room {
			return text
		}
	}

	return texts[len(texts)-1]
}

// DrawRightAligned draws segments in a row that ends before a column, with gap blank cells between
// them. The cells of the gaps keep the row's styles.
//
// Parameters:
//   - cv: the canvas to draw on.
//   - end: the column after the last segment.
//   - row: the row.
//   - gap: the blank cells between two segments.
//   - segments: the segments, from left to right.
//
// Returns:
//   - []int: the first column of each segment.
func DrawRightAligned(cv *canvas.Canvas, end, row, gap int, segments []Segment) []int {
	width := gap * (len(segments) - 1)
	for _, seg := range segments {
		width += canvas.Width(seg.Text)
	}

	col := end - width
	cols := make([]int, 0, len(segments))

	for _, seg := range segments {
		cols = append(cols, col)

		col += cv.Text(col, row, seg.Text, seg.Style, -1) + gap
	}

	return cols
}
