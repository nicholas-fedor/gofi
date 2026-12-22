// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package graphics

import (
	"bytes"
	"encoding/base64"
	"fmt"
	"image"
	"image/png"

	"github.com/charmbracelet/x/ansi"
	"github.com/charmbracelet/x/ansi/iterm2"
)

// encodeITerm2 returns a picture as an iTerm2 inline image that fills cols by rows cells.
//
// The size is in cells, because iTerm2 versions differ in whether they report the size of a cell in
// points or in pixels, and older ones report none. The terminal scales the picture to the cells.
//
// Parameters:
//   - img: the picture.
//   - cols: the width in cells.
//   - rows: the height in cells.
//
// Returns:
//   - string: the image, an OSC 1337 sequence.
//   - error: the encoding failure.
func encodeITerm2(img image.Image, cols, rows int) (string, error) {
	var file bytes.Buffer

	err := png.Encode(&file, img)
	if err != nil {
		return "", fmt.Errorf("encode iterm2 image: %w", err)
	}

	return ansi.ITerm2(iterm2.File{
		Name: "", Size: int64(file.Len()), Width: iterm2.Cells(cols), Height: iterm2.Cells(rows),
		IgnoreAspectRatio: true, Inline: true, DoNotMoveCursor: true,
		Content: []byte(base64.StdEncoding.EncodeToString(file.Bytes())),
	}), nil
}
