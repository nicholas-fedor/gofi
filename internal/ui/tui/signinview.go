// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package tui

import (
	"fmt"
	"strings"
	"time"

	"github.com/nicholas-fedor/gofi/internal/ui/theme"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/canvas"
)

// Layout of the sign-in codes, from the Link Plex and Quick Connect boards.
const (
	// codePadding is the blank cells either side of a code inside its box.
	codePadding = 2
	// codeBoxRows is the rows a code's box takes: its borders and the code.
	codeBoxRows = 3
	// secondsPerMinute splits a countdown into minutes and seconds.
	secondsPerMinute = 60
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
func drawCodeBox(cv *canvas.Canvas, box *rect, row int, code string, pal *palette) {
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
func drawCodeText(cv *canvas.Canvas, box *rect, row int, shown string, padding int, pal *palette) {
	width := canvas.Width(shown) + 2*padding + borderCells

	place := rect{col: box.col + (box.width-width)/halves, row: row, width: width, height: codeBoxRows}
	border, inside := pal.style(theme.BorderFocus, theme.Surface, false), pal.style(theme.Text, theme.Surface, false)
	drawRoundBox(cv, &place, border, inside)
	cv.Text(place.col+1+padding, row+1, shown, pal.style(theme.Accent, theme.Surface, true), -1)
}

// countdown returns how long is left until a time, as minutes and seconds, such as 14:32.
//
// Parameters:
//   - left: the time left, which reads as 0:00 once it is gone.
//
// Returns:
//   - string: the countdown.
func countdown(left time.Duration) string {
	seconds := max(int(left/time.Second), 0)

	return fmt.Sprintf("%d:%02d", seconds/secondsPerMinute, seconds%secondsPerMinute)
}
