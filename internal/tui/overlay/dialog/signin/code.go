// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package signin

import (
	"strings"

	"github.com/nicholas-fedor/gofi/internal/tui/foundations/canvas"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/layout"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/style"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/theme"
)

// Layout of the sign-in codes, from the Link Plex and Quick Connect boards. It also lays out the
// dialogs that show a code alone, such as Link Plex and the Google sign-in of Add YouTube.
const (
	// CodeWidth is the width of a dialog that shows a code alone, borders included.
	CodeWidth = 56
	// CodeHeight is the height of a dialog that shows a code alone, borders included.
	CodeHeight = 14
	// CodeRow is the row of the top border of the code's box in a dialog that shows a code
	// alone.
	CodeRow = 4
	// CodeStatusRow is the row of the status line in a dialog that shows a code alone.
	CodeStatusRow = 8
	// codePadding is the blank cells either side of a code inside its box.
	codePadding = 2
	// TextCodePadding is the blank cells either side of a code that shows as the service gives
	// it, such as Google's, inside its box.
	TextCodePadding = 5
	// CodeRows is the rows a code's box takes: its borders and the code.
	CodeRows = 3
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

// DrawCode draws a sign-in code in a box of its own, in the middle of the dialog's width. The
// code shows spaced, in the accent and bold, with 2 blank cells either side. Its border is in the
// focus color.
//
// Parameters:
//   - cv: the canvas to draw on.
//   - box: the dialog's box.
//   - row: the row of the code box's top border.
//   - code: the code.
//   - pal: the styles to draw with.
func DrawCode(cv *canvas.Canvas, box *layout.Rect, row int, code string, pal *style.Palette) {
	DrawCodeText(cv, box, row, spacedCode(code), codePadding, pal)
}

// DrawCodeText draws a sign-in code as it shows, in a box of its own in the middle of the
// dialog's width. The code shows in the accent and bold, with padding cells either side. Its
// border is in the focus color.
//
// Parameters:
//   - cv: the canvas to draw on.
//   - box: the dialog's box.
//   - row: the row of the code box's top border.
//   - shown: the code as it shows, such as "K 7 Q 4" or "GQVQ-JKEC".
//   - padding: the blank cells either side of the code.
//   - pal: the styles to draw with.
func DrawCodeText(cv *canvas.Canvas, box *layout.Rect, row int, shown string, padding int, pal *style.Palette) {
	width := canvas.Width(shown) + 2*padding + style.BorderCells

	place := layout.Rect{Col: box.Col + (box.Width-width)/layout.Halves, Row: row, Width: width, Height: CodeRows}
	border, inside := pal.Style(theme.BorderFocus, theme.Surface, false), pal.Style(theme.Text, theme.Surface, false)
	style.DrawRoundBox(cv, &place, border, inside)
	cv.Text(place.Col+1+padding, row+1, shown, pal.Style(theme.Accent, theme.Surface, true), -1)
}
