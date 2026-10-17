// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package tui

import (
	"strings"

	"github.com/nicholas-fedor/gofi/internal/ui/theme"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/canvas"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/layout"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/style"
)

// Layout of the sign-in codes, from the Link Plex and Quick Connect boards.
const (
	// codePadding is the blank cells either side of a code inside its box.
	codePadding = 2
	// codeBoxRows is the rows a code's box takes: its borders and the code.
	codeBoxRows = 3
)

// spacedCode returns a sign-in code with a space between its characters, as the boards show
// it, such as "K 7 Q 4".
//
// Parameters:
//   - code: the code.
//
// Returns:
//   - string: the spaced code.
func spacedCode(code string) string {
	return strings.Join(strings.Split(code, ""), " ")
}

// drawCodeBox draws a sign-in code in a box of its own, in the middle of the dialog's width: the
// code in the accent and bold, spaced, with codePadding cells either side, in a border in the
// focus color.
//
// Parameters:
//   - cv: the canvas to draw on.
//   - box: the dialog's box.
//   - row: the row of the code box's top border.
//   - code: the code.
//   - pal: the styles to draw with.
func drawCodeBox(cv *canvas.Canvas, box *layout.Rect, row int, code string, pal *style.Palette) {
	drawCodeText(cv, box, row, spacedCode(code), codePadding, pal)
}

// drawCodeText draws a sign-in code as it shows, in a box of its own in the middle of the
// dialog's width: the code in the accent and bold, with padding cells either side, in a border
// in the focus color.
//
// Parameters:
//   - cv: the canvas to draw on.
//   - box: the dialog's box.
//   - row: the row of the code box's top border.
//   - shown: the code as it shows, such as "K 7 Q 4" or "GQVQ-JKEC".
//   - padding: the blank cells either side of the code.
//   - pal: the styles to draw with.
func drawCodeText(cv *canvas.Canvas, box *layout.Rect, row int, shown string, padding int, pal *style.Palette) {
	width := canvas.Width(shown) + 2*padding + style.BorderCells

	place := layout.Rect{Col: box.Col + (box.Width-width)/layout.Halves, Row: row, Width: width, Height: codeBoxRows}
	border, inside := pal.Style(theme.BorderFocus, theme.Surface, false), pal.Style(theme.Text, theme.Surface, false)
	style.DrawRoundBox(cv, &place, border, inside)
	cv.Text(place.Col+1+padding, row+1, shown, pal.Style(theme.Accent, theme.Surface, true), -1)
}
