// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package canvas

import (
	"testing"

	"github.com/charmbracelet/x/ansi"
	"github.com/stretchr/testify/assert"
)

// TestPictures covers placed pictures:
//   - one that nothing drew over is shown.
//   - one with a cell drawn over or a cell's background changed after it was placed is left
//     out.
//   - one not wholly on the canvas is never placed.
func TestPictures(t *testing.T) {
	t.Parallel()

	plain := Style{FG: nil, BG: nil, Bold: false, Italic: false, Underline: false}
	cv := New(10, 5, plain)

	cv.Picture(0, 0, 3, 2, "kept")
	cv.Picture(5, 1, 3, 2, "covered")
	cv.Picture(1, 3, 2, 2, "restyled")
	cv.Picture(8, 4, 3, 2, "off the canvas")
	cv.Picture(-1, 0, 2, 2, "off the left")

	cv.Text(6, 2, "x", plain, 1)
	cv.Fill(2, 4, 1, 1, Style{FG: nil, BG: ansi.BrightBlack, Bold: false, Italic: false, Underline: false})

	assert.Equal(t, []Picture{{Tag: "kept", Col: 0, Row: 0, Width: 3, Height: 2}}, cv.Pictures())
}

// TestPicturesNone covers a canvas with no pictures placed.
func TestPicturesNone(t *testing.T) {
	t.Parallel()

	assert.Empty(t, New(4, 4, Style{FG: nil, BG: nil, Bold: false, Italic: false, Underline: false}).Pictures())
}
