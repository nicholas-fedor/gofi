// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package canvas

import (
	"github.com/charmbracelet/x/ansi"
)

// escapes holds the escape sequence of each style a canvas has rendered, by style.
//
// A theme has a few dozen styles, but cover art can bring many more. The sequences start over at
// 1,024 so they never grow without end.
type escapes struct {
	// byStyle maps each style to its sequence, or is nil before the first.
	byStyle map[Style]string
}

// maxEscapes is how many escape sequences a canvas keeps before it starts over.
const maxEscapes = 1024

// of returns the escape sequence that switches to style.
//
// It keeps the sequence from the last time the canvas rendered the style. Render compares styles by
// value, so each one can be a key.
//
// Parameters:
//   - style: the style.
//
// Returns:
//   - string: the SGR escape sequence.
func (e *escapes) of(style Style) string {
	if seq, ok := e.byStyle[style]; ok {
		return seq
	}

	if e.byStyle == nil || len(e.byStyle) >= maxEscapes {
		e.byStyle = make(map[Style]string)
	}

	seq := sgr(style)

	e.byStyle[style] = seq

	return seq
}

// sgr returns the escape sequence that switches to style from any previous style.
//
// It always sets both colors. The terminal's own colors take the basic codes, which are 30 to 37
// and 90 to 97 for a foreground and 40 to 47 and 100 to 107 for a background.
//
// The default foreground and background take 39 and 49. A color of the xterm palette, an
// [ansi.IndexedColor], takes the 256-color codes 38;5 and 48;5. Any other color takes the 24-bit
// codes 38;2 and 48;2.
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
