// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package graphics

import (
	"bytes"
	"fmt"
	"image"
	"strings"

	"github.com/charmbracelet/x/ansi"
	"github.com/charmbracelet/x/ansi/sixel"
)

// Place is a sixel image to draw at a cell of the screen.
type Place struct {
	// Image is the image, as [EncodeSixel] encodes it.
	Image string
	// Col is the column of the image's top left cell, from 0.
	Col int
	// Row is the row of the image's top left cell, from 0.
	Row int
}

// Parts of a sixel image.
const (
	// SixelBand is how many rows of pixels a sixel band draws. A picture a whole number of
	// bands tall ends where its pixels do, so it draws nothing below its cells.
	SixelBand = 6
	// sixelAspect is the parameter for the aspect ratio of a pixel. It is 0, for the raster
	// attributes to set it.
	sixelAspect = 0
	// sixelKeep is the background parameter that leaves the cells behind unset pixels as they
	// are.
	sixelKeep = 1
	// sixelGrid is the grid size parameter, which terminals ignore.
	sixelGrid = 0
)

// EncodeSixel returns a picture as a sixel image, in at most 256 colors.
//
// Parameters:
//   - img: the picture.
//
// Returns:
//   - string: the image, a DCS sequence.
//   - error: the encoding failure.
func EncodeSixel(img image.Image) (string, error) {
	var data bytes.Buffer

	err := new(sixel.Encoder).Encode(&data, img)
	if err != nil {
		return "", fmt.Errorf("encode sixel: %w", err)
	}

	return ansi.SixelGraphics(sixelAspect, sixelKeep, sixelGrid, data.Bytes()), nil
}

// Paint returns the sequences that draw sixel images at their cells. They put the cursor back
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
