// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package graphics

import (
	"image"
	"strings"

	"github.com/charmbracelet/x/ansi"
)

// Place is a painted image to draw at a cell of the screen.
type Place struct {
	// Image is the image's sequence.
	Image string
	// Col is the column of the image's top left cell, from 0.
	Col int
	// Row is the row of the image's top left cell, from 0.
	Row int
}

// EncodePainted draws a picture over cols by rows cells and returns it as an image of a painted
// protocol. Any protocol but [ITerm2] encodes sixel.
//
// Parameters:
//   - protocol: the painted protocol.
//   - cols: the width in cells.
//   - rows: the height in cells.
//   - cell: the size of a cell in pixels.
//   - draw: draws the picture at a size in pixels. A sixel picture is a whole number of sixel bands
//     tall, which can end above the bottom of its cells.
//
// Returns:
//   - string: the image's sequence.
//   - error: the encoding failure.
func EncodePainted(
	protocol Protocol, cols, rows int, cell Size, draw func(width, height int) image.Image,
) (string, error) {
	width, height := cols*cell.Width, rows*cell.Height

	if protocol == ITerm2 {
		return encodeITerm2(draw(width, height), cols, rows)
	}

	return encodeSixel(draw(width, height-height%SixelBand))
}

// Paint returns the sequences that draw painted images at their cells. They put the cursor back
// where it was, with its attributes, so whatever draws the screen finds it as it left it.
//
// Parameters:
//   - places: the images and their cells.
//
// Returns:
//   - string: the sequences, or "" for no images.
func Paint(places []Place) string {
	if len(places) == 0 {
		return ""
	}

	var out strings.Builder

	_, _ = out.WriteString(ansi.SaveCursor)

	for _, place := range places {
		_, _ = out.WriteString(ansi.CursorPosition(place.Col+1, place.Row+1))
		_, _ = out.WriteString(place.Image)
	}

	_, _ = out.WriteString(ansi.RestoreCursor)

	return out.String()
}
