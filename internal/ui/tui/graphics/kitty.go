// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package graphics

import (
	"fmt"
	"image"
	"math"
	"strconv"
	"strings"

	"github.com/charmbracelet/x/ansi"
	"github.com/charmbracelet/x/ansi/kitty"
)

// ID is a kitty graphics image ID as the foreground color of its placeholders: its three low
// bytes are the red, green and blue channels, which the terminal reads back as the ID. Its own
// type keeps it apart from the theme's colors, so restyling the screen leaves it alone.
type ID uint32

// Parts of a kitty graphics image's placeholders.
const (
	// channelBits is how far apart the ID's channels sit, and how far green sits from blue.
	channelBits = 8
	// redShift is how far red sits from blue.
	redShift = 2 * channelBits
	// channelScale widens an 8-bit channel to the 16 bits of [color.Color.RGBA].
	channelScale = 0x101
	// opaque is the alpha of an ID's color.
	opaque = 0xFFFF
)

// RGBA returns the ID's color: its three low bytes as the red, green and blue channels, opaque.
//
// Returns:
//   - r: the red channel, from the ID's third byte.
//   - g: the green channel, from its second byte.
//   - b: the blue channel, from its first byte.
//   - a: the alpha channel, opaque.
//
//nolint:nonamedreturns // Same-type returns need names.
func (id ID) RGBA() (r, g, b, a uint32) {
	channel := func(shift int) uint32 { return (uint32(id>>shift) & math.MaxUint8) * channelScale }

	return channel(redShift), channel(channelBits), channel(0), opaque
}

// Upload returns the sequences that send a picture to the terminal as a kitty graphics image
// under an ID. The image gets a virtual placement over cols by rows cells, which the ID's
// placeholders show. The terminal scales the picture to the cells, so a picture already their
// size in pixels shows at the terminal's own resolution. Inside tmux each chunk passes through to
// the terminal tmux runs in. The terminal answers only an upload that fails.
//
// Parameters:
//   - id: the image's ID.
//   - img: the picture.
//   - cols: the width of the placement in cells.
//   - rows: the height of the placement in cells.
//   - term: where gofi runs.
//
// Returns:
//   - string: the sequences, to write to the terminal as they are.
//   - error: the encoding failure.
func Upload(id ID, img image.Image, cols, rows int, term Terminal) (string, error) {
	var out strings.Builder

	var chunk func(string) string

	if term.Tmux {
		chunk = Passthrough
	}

	// The options are set one by one, leaving the rest zero, since the struct keeps a
	// deprecated field a literal would have to name.
	var opts kitty.Options

	opts.Action, opts.Quiet, opts.ID = kitty.TransmitAndPut, 1, int(id)
	opts.Format, opts.Transmission, opts.Chunk, opts.ChunkFormatter = kitty.PNG, kitty.Direct, true, chunk
	opts.Columns, opts.Rows, opts.VirtualPlacement = cols, rows, true

	err := kitty.EncodeGraphics(&out, img, &opts)
	if err != nil {
		return "", fmt.Errorf("encode kitty graphics: %w", err)
	}

	return out.String(), nil
}

// Delete returns the sequence that deletes a kitty graphics image and frees its data, passed
// through tmux inside it. The terminal does not answer it.
//
// Parameters:
//   - id: the image's ID.
//   - term: where gofi runs.
//
// Returns:
//   - string: the sequence.
func Delete(id ID, term Terminal) string {
	seq := ansi.KittyGraphics(nil, "a=d", "d=I", "i="+strconv.FormatUint(uint64(id), 10), "q=2")
	if term.Tmux {
		return Passthrough(seq)
	}

	return seq
}

// Placeholder returns the text of one cell of a kitty graphics image's placeholders. It is the
// placeholder character with diacritics for the cell's row and column in the image. Every cell
// carries both, so a cell the screen redraws alone still shows its part.
//
// Parameters:
//   - row: the cell's row in the image, from 0.
//   - col: the cell's column in the image, from 0.
//
// Returns:
//   - string: the cell's text.
func Placeholder(row, col int) string {
	return string(kitty.Placeholder) + string(kitty.Diacritic(row)) + string(kitty.Diacritic(col))
}
