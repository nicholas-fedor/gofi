// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package canvas

import (
	"image/color"
	"strings"
	"unicode/utf8"

	"github.com/charmbracelet/x/ansi"

	"github.com/nicholas-fedor/gofi/internal/tui/foundations/layout"
)

// Style is how a cell is drawn. A color can be one of four kinds:
//   - an [ansi.BasicColor] for one of the terminal's 16 colors.
//   - an [ansi.IndexedColor] for one of the xterm palette's 256 colors.
//   - nil for the terminal's default foreground or background.
//   - any other [color.Color] for a 24-bit color.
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

// Scroller shows a text too wide for its cells, such as a title that scrolls around.
type Scroller interface {
	// Scroll returns what shows of a text in a width of cells, at most that wide.
	Scroll(text string, width int) string
}

// Canvas is a grid of cells.
type Canvas struct {
	// scroller shows the texts that scroll, or is nil to cut them all short.
	scroller Scroller
	// escapes holds the escape sequence of each style Render has switched to.
	escapes escapes
	// cells holds the grid row by row.
	cells []cell
	// zones are the zones the pointer can hit, in the order they were marked.
	zones Zones
	// cuts are the texts cut short to fit, in the order they were drawn.
	cuts Cuts
	// pictures are the pictures drawn over cells, in the order they were placed.
	pictures []placed
	// width is the number of columns.
	width int
	// height is the number of rows.
	height int
	// rendered is how many bytes Render wrote last, which sizes its next output.
	rendered int
}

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
	cv := &Canvas{
		scroller: nil, cells: nil, zones: nil, cuts: nil, pictures: nil, escapes: escapes{byStyle: nil}, width: 0,
		height: 0, rendered: 0,
	}
	cv.Reset(width, height, style)

	return cv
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

		// Only the edges can split a wide grapheme, as put would see it. A continuation at the
		// left edge loses its start. One past the right edge is orphaned.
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
// style resets the previous one and sets both colors.
//
// Returns:
//   - string: the rows joined by newlines, each ending with a style reset.
func (c *Canvas) Render() string {
	out := make([]byte, 0, c.rendered)

	for row := range c.height {
		if row > 0 {
			out = append(out, '\n')
		}

		var active *Style

		line := c.cells[row*c.width : (row+1)*c.width]

		for i := range line {
			current := &line[i]
			if current.text == "" {
				continue
			}

			if active == nil || *active != current.style {
				out = append(out, c.escapes.of(current.style)...)
				// The pointer remains valid, since Render writes no cell.
				active = &current.style
			}

			out = append(out, current.text...)
		}

		out = append(out, ansi.ResetStyle...)
	}

	c.rendered = len(out)

	return string(out)
}

// Reset makes the canvas one of spaces of a new size and style, as [New] makes one. It keeps the
// memory of its cells and the escape sequences it has rendered, which lets a canvas drawn again
// every frame allocate little. The zones, cuts and pictures start anew, as whoever took them from
// an earlier frame may still hold them.
//
// Parameters:
//   - width: the number of columns. Negative values mean zero.
//   - height: the number of rows. Negative values mean zero.
//   - style: the style of every cell.
func (c *Canvas) Reset(width, height int, style Style) {
	width, height = max(width, 0), max(height, 0)

	if cap(c.cells) < width*height {
		c.cells = make([]cell, width*height) //nolint:makezero // Filled by index, not append.
	}

	c.cells = c.cells[:width*height]
	c.width, c.height, c.zones, c.cuts, c.pictures = width, height, nil, nil, nil
	c.Fill(0, 0, width, height, style)
}

// Restyle replaces the style of every cell with what restyle returns for it and keeps the text.
// A caller can use it to dim the screen behind an overlay.
//
// Parameters:
//   - restyle: the new style of a cell, given its current one.
func (c *Canvas) Restyle(restyle func(Style) Style) {
	for i := range c.cells {
		c.cells[i].style = restyle(c.cells[i].style)
	}
}

// RestyleArea replaces the style of each cell of an area with what restyle returns for it and
// keeps the text, as [Canvas.Restyle] does for the whole canvas. Cells outside the canvas are
// ignored.
//
// Parameters:
//   - area: the cells to restyle.
//   - restyle: the new style of a cell, given its current one.
func (c *Canvas) RestyleArea(area layout.Rect, restyle func(Style) Style) {
	for row := max(area.Row, 0); row < min(area.Row+area.Height, c.height); row++ {
		for col := max(area.Col, 0); col < min(area.Col+area.Width, c.width); col++ {
			i := row*c.width + col

			c.cells[i].style = restyle(c.cells[i].style)
		}
	}
}

// ScrollWith sets what shows the texts that scroll, which [Canvas.Scrolled] asks. A new canvas
// has none, and [Canvas.Reset] keeps it.
//
// Parameters:
//   - scroller: what shows the texts that scroll, or nil to cut them all short.
func (c *Canvas) ScrollWith(scroller Scroller) {
	c.scroller = scroller
}

// Scrolled returns what shows of a text that may scroll in a width of cells, such as the playing
// title. Without a scroller, it is the text cut short with "…", as [Fit] cuts it.
//
// Parameters:
//   - text: the text.
//   - width: the width in cells.
//
// Returns:
//   - string: what shows, at most width cells wide.
func (c *Canvas) Scrolled(text string, width int) string {
	if c.scroller == nil {
		return Fit(text, width)
	}

	return c.scroller.Scroll(text, width)
}

// StyleAt returns the style of one cell.
//
// Parameters:
//   - col: the column of the cell.
//   - row: the row of the cell.
//
// Returns:
//   - Style: the style of the cell, or the zero style for a cell outside the canvas.
func (c *Canvas) StyleAt(col, row int) Style {
	if col < 0 || col >= c.width || row < 0 || row >= c.height {
		return Style{FG: nil, BG: nil, Bold: false, Italic: false, Underline: false}
	}

	return c.cells[row*c.width+col].style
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

	// A byte that is not UTF-8 shows as U+FFFD rather than reaching the terminal as it is.
	if !utf8.ValidString(text) {
		text = strings.ToValidUTF8(text, "\ufffd")
	}

	for text != "" && written < limit {
		cluster, width := firstCluster(text)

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
