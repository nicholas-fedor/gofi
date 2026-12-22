// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package graphics

import (
	"bytes"
	"fmt"
	"image"

	"github.com/charmbracelet/x/ansi"
	"github.com/charmbracelet/x/ansi/sixel"
)

// Parts of a sixel image.
const (
	// SixelBand is how many rows of pixels a sixel band draws. A picture a whole number of bands
	// tall ends where its pixels do, so it draws nothing below its cells.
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

// encodeSixel returns a picture as a sixel image, in at most 256 colors.
//
// Parameters:
//   - img: the picture.
//
// Returns:
//   - string: the image, a DCS sequence.
//   - error: the encoding failure.
func encodeSixel(img image.Image) (string, error) {
	var data bytes.Buffer

	err := new(sixel.Encoder).Encode(&data, img)
	if err != nil {
		return "", fmt.Errorf("encode sixel: %w", err)
	}

	return ansi.SixelGraphics(sixelAspect, sixelKeep, sixelGrid, data.Bytes()), nil
}
