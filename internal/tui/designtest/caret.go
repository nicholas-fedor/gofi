// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package designtest

import "github.com/nicholas-fedor/gofi/internal/tui/foundations/canvas"

// CaretMark is the mark [CaretPlain] puts on the caret's cell, the left edge of the cell where the
// terminal's bar cursor shows.
const CaretMark = "▏"

// CaretPlain returns a canvas as plain text, as [canvas.Canvas.Plain] does, with [CaretMark] on
// the caret's cell. A test reads where typing goes from it, as the terminal's cursor shows it.
//
// Parameters:
//   - cv: the canvas.
//
// Returns:
//   - string: the rows, joined by newlines.
func CaretPlain(cv *canvas.Canvas) string {
	caret, ok := cv.Caret()
	if !ok {
		return cv.Plain()
	}

	marked := canvas.New(cv.Width(), cv.Height(), canvas.Style{})
	marked.Paste(cv, 0, 0, cv.Width())
	marked.Text(caret.Col, caret.Row, CaretMark, canvas.Style{}, 1)

	return marked.Plain()
}
