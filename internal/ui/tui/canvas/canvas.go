// Copyright (c) 2026 - Nicholas Fedor <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

// Package canvas is a fixed grid of terminal cells. The TUI draws every frame onto a canvas,
// cell by cell like the design grid, then renders it to ANSI text.
package canvas

import (
	"image/color"
	"strings"

	"github.com/charmbracelet/x/ansi"
)

// ellipsis marks truncated text.
const ellipsis = "…"

// Style is how a cell is drawn. Nil colors use the terminal default.
type Style struct {
	FG        color.Color
	BG        color.Color
	Bold      bool
	Italic    bool
	Underline bool
}

// cell is one grid position. A wide grapheme fills its first cell and leaves the next one as a
// continuation with an empty text.
type cell struct {
	style Style
	text  string
}

// Canvas is a grid of cells.
type Canvas struct {
	cells  []cell
	width  int
	height int
}

// New returns a canvas of spaces in style.
func New(width, height int, style Style) *Canvas {
	width, height = max(width, 0), max(height, 0)

	c := &Canvas{width: width, height: height, cells: make([]cell, width*height)}
	c.Fill(0, 0, width, height, style)

	return c
}

// Width returns the canvas width in cells.
func (c *Canvas) Width() int {
	return c.width
}

// Height returns the canvas height in cells.
func (c *Canvas) Height() int {
	return c.height
}

// Fill sets a rectangle to spaces in style. Parts outside the canvas are ignored.
func (c *Canvas) Fill(x, y, w, h int, style Style) {
	for row := max(y, 0); row < min(y+h, c.height); row++ {
		for col := max(x, 0); col < min(x+w, c.width); col++ {
			c.put(col, row, cell{text: " ", style: style})
		}
	}
}

// Text writes text at x, y without wrapping and returns the width written. Text past maxWidth or
// the canvas edge is cut. A negative maxWidth means no limit other than the edge.
func (c *Canvas) Text(x, y int, text string, style Style, maxWidth int) int {
	if y < 0 || y >= c.height {
		return 0
	}

	limit := c.width - x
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

		col := x + written

		// A wide grapheme that does not fit becomes a space.
		if written+width > limit {
			if col >= 0 {
				c.put(col, y, cell{text: " ", style: style})
			}

			written++

			break
		}

		if col >= 0 {
			c.put(col, y, cell{text: cluster, style: style})

			for i := 1; i < width; i++ {
				c.put(col+i, y, cell{style: style})
			}
		}

		written += width
	}

	return written
}

// put sets one cell, clearing the other half of any wide grapheme it overwrites.
func (c *Canvas) put(x, y int, value cell) {
	if x < 0 || x >= c.width || y < 0 || y >= c.height {
		return
	}

	i := y*c.width + x

	// Overwriting a continuation cell breaks the wide grapheme to its left.
	if c.cells[i].text == "" && x > 0 {
		c.cells[i-1] = cell{text: " ", style: c.cells[i-1].style}
	}

	// Overwriting the start of a wide grapheme leaves its continuation orphaned.
	if x+1 < c.width && c.cells[i+1].text == "" && value.text != "" {
		c.cells[i+1] = cell{text: " ", style: c.cells[i+1].style}
	}

	c.cells[i] = value
}

// Plain returns the canvas as text without styles, one line per row. Trailing spaces are kept so
// that every line has the canvas width.
func (c *Canvas) Plain() string {
	var b strings.Builder

	for row := range c.height {
		if row > 0 {
			b.WriteByte('\n')
		}

		for _, current := range c.cells[row*c.width : (row+1)*c.width] {
			b.WriteString(current.text)
		}
	}

	return b.String()
}

// Render returns the canvas as ANSI text, emitting a new style only where it changes.
func (c *Canvas) Render() string {
	var b strings.Builder

	for row := range c.height {
		if row > 0 {
			b.WriteByte('\n')
		}

		var active *Style

		for _, current := range c.cells[row*c.width : (row+1)*c.width] {
			if current.text == "" {
				continue
			}

			if active == nil || *active != current.style {
				b.WriteString(sgr(current.style))

				style := current.style
				active = &style
			}

			b.WriteString(current.text)
		}

		b.WriteString(ansi.ResetStyle)
	}

	return b.String()
}

// sgr returns the escape sequence that switches to style from any previous style.
func sgr(style Style) string {
	seq := ansi.NewStyle().Reset()

	if style.FG != nil {
		seq = seq.ForegroundColor(style.FG)
	}

	if style.BG != nil {
		seq = seq.BackgroundColor(style.BG)
	}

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

// Width returns the display width of s in cells.
func Width(s string) int {
	return ansi.StringWidth(s)
}
