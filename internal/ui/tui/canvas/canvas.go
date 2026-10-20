// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package canvas

import (
	"image/color"

	"github.com/charmbracelet/x/ansi"
)

// Style is how a cell is drawn. A color is an [ansi.BasicColor] for one of the terminal's 16
// colors, an [ansi.IndexedColor] for one of the xterm palette's 256 colors, nil for the
// terminal's default foreground or background, or any other [color.Color] for a 24-bit color.
type Style struct {
	// FG is the foreground color, or nil for the terminal's default foreground.
	FG color.Color
	// BG is the background color, or nil for the terminal's default background.
	BG color.Color
	// Bold draws the text bold.
	Bold bool
	// Italic draws the text italic.
	Italic bool
	// Underline draws the text underlined.
	Underline bool
}

// cell is one grid position. A wide grapheme fills its first cell and leaves the next one as a
// continuation with an empty text.
type cell struct {
	// style is how the cell is drawn.
	style Style
	// text is the grapheme in the cell, or empty for a continuation.
	text string
}

// Canvas is a grid of cells.
type Canvas struct {
	// cells holds the grid row by row.
	cells []cell
	// zones are the zones the pointer can hit, in the order they were marked.
	zones Zones
	// pictures are the pictures drawn over cells, in the order they were placed.
	pictures []placed
	// width is the number of columns.
	width int
	// height is the number of rows.
	height int
}

// ellipsis marks truncated text.
const ellipsis = "…"

// New returns a canvas of spaces in style.
//
// Parameters:
//   - width: the number of columns. Negative values mean zero.
//   - height: the number of rows. Negative values mean zero.
//   - style: the style of every cell.
//
// Returns:
//   - *Canvas: the new canvas.
func New(width, height int, style Style) *Canvas {
	width, height = max(width, 0), max(height, 0)

	c := &Canvas{width: width, height: height, cells: make([]cell, width*height), zones: nil, pictures: nil}
	c.Fill(0, 0, width, height, style)

	return c
}

// Fill sets a rectangle to spaces in style. Parts outside the canvas are ignored.
//
// Parameters:
//   - x: the left column.
//   - y: the top row.
//   - w: the width in cells.
//   - h: the height in cells.
//   - style: the style of the filled cells.
func (c *Canvas) Fill(x, y, w, h int, style Style) {
	left, right := max(x, 0), min(x+w, c.width)
	top, bottom := max(y, 0), min(y+h, c.height)

	if left >= right {
		return
	}

	blank := cell{text: " ", style: style}

	for row := top; row < bottom; row++ {
		line := c.cells[row*c.width : (row+1)*c.width]

		// Only the edges can split a wide grapheme, as put would see it: a continuation at the
		// left edge loses its start, and one past the right edge is orphaned.
		if left > 0 && line[left].text == "" {
			line[left-1].text = " "
		}

		if right < c.width && line[right].text == "" {
			line[right].text = " "
		}

		for col := left; col < right; col++ {
			line[col] = blank
		}
	}
}

// Height returns the canvas height in cells.
//
// Returns:
//   - int: the number of rows.
func (c *Canvas) Height() int {
	return c.height
}

// Plain returns the canvas as text without styles, one line per row. Trailing spaces are kept so
// that every line has the canvas width.
//
// Returns:
//   - string: the rows joined by newlines.
func (c *Canvas) Plain() string {
	var out []byte

	for row := range c.height {
		if row > 0 {
			out = append(out, '\n')
		}

		for _, current := range c.cells[row*c.width : (row+1)*c.width] {
			out = append(out, current.text...)
		}
	}

	return string(out)
}

// Render returns the canvas as ANSI text, emitting a new style only where it changes. Each
// style resets the previous one and sets both colors, in the codes sgr describes.
//
// Returns:
//   - string: the rows joined by newlines, each ending with a style reset.
func (c *Canvas) Render() string {
	var out []byte

	for row := range c.height {
		if row > 0 {
			out = append(out, '\n')
		}

		var active *Style

		for _, current := range c.cells[row*c.width : (row+1)*c.width] {
			if current.text == "" {
				continue
			}

			if active == nil || *active != current.style {
				out = append(out, sgr(current.style)...)

				style := current.style

				active = &style
			}

			out = append(out, current.text...)
		}

		out = append(out, ansi.ResetStyle...)
	}

	return string(out)
}

// Text writes text at col, row without wrapping and returns the width written. Text past
// maxWidth or the canvas edge is cut. A negative maxWidth means no limit other than the edge.
//
// Parameters:
//   - col: the column of the first cell.
//   - row: the row to write on.
//   - text: the text to write.
//   - style: the style of the written cells.
//   - maxWidth: the most cells to write, or negative for no limit.
//
// Returns:
//   - int: the width written in cells, including cells cut off the left edge.
func (c *Canvas) Text(col, row int, text string, style Style, maxWidth int) int {
	if row < 0 || row >= c.height {
		return 0
	}

	limit := c.width - col
	if maxWidth >= 0 {
		limit = min(limit, maxWidth)
	}

	written := 0

	for text != "" && written < limit {
		cluster, width := ansi.FirstGraphemeCluster(text, ansi.GraphemeWidth)

		text = text[len(cluster):]

		if width == 0 {
			continue
		}

		// A wide grapheme that does not fit becomes a space.
		if written+width > limit {
			c.put(col+written, row, cell{text: " ", style: style})

			return written + 1
		}

		c.putCluster(col+written, row, cluster, width, style)

		written += width
	}

	return written
}

// Width returns the canvas width in cells.
//
// Returns:
//   - int: the number of columns.
func (c *Canvas) Width() int {
	return c.width
}

// put sets one cell, clearing the other half of any wide grapheme it overwrites. Cells outside
// the canvas are ignored.
//
// Parameters:
//   - col: the column of the cell.
//   - row: the row of the cell.
//   - value: the new cell.
func (c *Canvas) put(col, row int, value cell) {
	if col < 0 || col >= c.width || row < 0 || row >= c.height {
		return
	}

	i := row*c.width + col

	// Overwriting a continuation cell breaks the wide grapheme to its left.
	if c.cells[i].text == "" && col > 0 {
		c.cells[i-1] = cell{text: " ", style: c.cells[i-1].style}
	}

	// Overwriting the start of a wide grapheme leaves its continuation orphaned.
	if col+1 < c.width && c.cells[i+1].text == "" && value.text != "" {
		c.cells[i+1] = cell{text: " ", style: c.cells[i+1].style}
	}

	c.cells[i] = value
}

// putCluster writes one grapheme cluster and its continuation cells. A cluster that starts left
// of the canvas is skipped whole, so no orphaned continuation cells appear at the left edge.
//
// Parameters:
//   - col: the column of the first cell.
//   - row: the row to write on.
//   - cluster: the grapheme cluster.
//   - width: the display width of cluster in cells.
//   - style: the style of the written cells.
func (c *Canvas) putCluster(col, row int, cluster string, width int, style Style) {
	if col < 0 {
		return
	}

	c.put(col, row, cell{text: cluster, style: style})

	for i := 1; i < width; i++ {
		c.put(col+i, row, cell{text: "", style: style})
	}
}

// sgr returns the escape sequence that switches to style from any previous style. It always
// sets both colors, so the terminal's own colors take the basic codes: 30 to 37 and 90 to 97
// for a basic foreground, 40 to 47 and 100 to 107 for a basic background, and 39 and 49 for the
// default foreground and background. A color of the xterm palette, an [ansi.IndexedColor],
// takes the 256-color codes 38;5 and 48;5, and any other color the 24-bit codes 38;2 and 48;2.
//
// Parameters:
//   - style: the style to switch to.
//
// Returns:
//   - string: the SGR escape sequence.
func sgr(style Style) string {
	seq := ansi.NewStyle().Reset().ForegroundColor(style.FG).BackgroundColor(style.BG)

	if style.Bold {
		seq = seq.Bold()
	}

	if style.Italic {
		seq = seq.Italic(true)
	}

	if style.Underline {
		seq = seq.Underline(true)
	}

	return seq.String()
}

// Fit truncates s to width cells, ending with an ellipsis when it was cut.
func Fit(s string, width int) string {
	if width <= 0 {
		return ""
	}

	return ansi.Truncate(s, width, ellipsis)
}

// FitTail truncates text to its last width cells, starting with an ellipsis when it was cut, so
// the end of the text stays in view, as the end of a long query does next to its caret.
//
// Parameters:
//   - text: the text to fit.
//   - width: the most cells the result may take.
//
// Returns:
//   - string: text when it fits, its end behind an ellipsis when it does not, or "" when width
//     is not positive.
func FitTail(text string, width int) string {
	if width <= 0 {
		return ""
	}

	over := Width(text) - width
	if over <= 0 {
		return text
	}

	return ansi.TruncateLeft(text, over+Width(ellipsis), ellipsis)
}

// Width returns the display width of s in cells.
func Width(s string) int {
	return ansi.StringWidth(s)
}
