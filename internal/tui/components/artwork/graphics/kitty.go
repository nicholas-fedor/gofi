// Copyright (c) Nicholas Fedor 2027 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package graphics

import (
	"bytes"
	"encoding/base64"
	"fmt"
	"image"
	"image/color"
	"image/png"
	"math"
	"strconv"
	"strings"

	"github.com/charmbracelet/x/ansi"
	"github.com/charmbracelet/x/ansi/kitty"
)

// ID is the ID of a kitty graphics image, as the foreground color of the image's placeholders.
//
// Its three low bytes are the red, green, and blue channels. The terminal reads them back as the
// ID. Its own type keeps it apart from the theme's colors, so restyling the screen leaves it alone.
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

// The quiet mode of every image command, in which the terminal answers neither a success nor a failure.
//
// An answer that arrives as gofi quits or asks for a passphrase would be read as typed text.
const (
	// quiet is the mode as an option of [kitty.Options].
	quiet = 2
	// quietKey is the mode as a command's key.
	quietKey = "q=2"
)

// RGBA returns the ID's color, which is opaque, with its three low bytes as the red, green, and
// blue channels.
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

// Upload returns the sequences that send a picture to the terminal as a kitty graphics image under
// an ID.
//
// The image gets a virtual placement over cols by rows cells, which the ID's placeholders show. The
// terminal scales the picture to the cells, so a picture already their size in pixels shows at the
// terminal's own resolution. Inside tmux each chunk passes through to the terminal tmux runs in.
// The terminal does not answer, even when it refuses the image.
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

	opts := placed(id, cols, rows)

	opts.Chunk = true

	if term.Tmux {
		opts.ChunkFormatter = ansi.TmuxPassthrough
	}

	err := kitty.EncodeGraphics(&out, img, &opts)
	if err != nil {
		return "", fmt.Errorf("encode kitty graphics: %w", err)
	}

	return out.String(), nil
}

// UploadPicture returns the sequences that send a PNG file to the terminal as it is, as a kitty
// graphics image under an ID with a virtual placement over cols by rows cells.
//
// The picture is neither decoded nor drawn. It reports false for a file that has to be drawn first.
// That is any but an opaque PNG image of exactly the placement's size in pixels.
//
// The terminal would fit an image of another size into the cells in its own way, and would show the
// cells through an image that is not opaque.
//
// Parameters:
//   - id: the image's ID.
//   - file: the PNG file.
//   - size: the size of the placement in the terminal's pixels.
//   - cols: the width of the placement in cells.
//   - rows: the height of the placement in cells.
//   - term: where gofi runs.
//
// Returns:
//   - string: the sequences, to write to the terminal as they are.
//   - bool: whether the file is sent as it is.
func UploadPicture(id ID, file []byte, size image.Point, cols, rows int, term Terminal) (string, bool) {
	if !fills(file, size) {
		return "", false
	}

	var out strings.Builder

	opts := placed(id, cols, rows)
	payload := base64.StdEncoding.EncodeToString(file)

	for start := 0; start < len(payload); start += kitty.MaxChunkSize {
		end := min(start+kitty.MaxChunkSize, len(payload))

		// The first chunk has the image's options. Each later one repeats only the quiet mode.
		keys := []string{quietKey}
		if start == 0 {
			keys = opts.Options()
		}

		switch {
		case end < len(payload):
			keys = append(keys, "m=1")
		case start > 0:
			keys = append(keys, "m=0")
		default:
			// An image in one chunk says nothing of chunks.
		}

		seq := ansi.KittyGraphics([]byte(payload[start:end]), keys...)
		if term.Tmux {
			seq = ansi.TmuxPassthrough(seq)
		}

		out.WriteString(seq)
	}

	return out.String(), true
}

// Delete returns the sequence that deletes a kitty graphics image and frees its data, passed
// through tmux inside it, which the terminal does not answer.
//
// Parameters:
//   - id: the image's ID.
//   - term: where gofi runs.
//
// Returns:
//   - string: the sequence.
func Delete(id ID, term Terminal) string {
	seq := ansi.KittyGraphics(nil, "a=d", "d=I", "i="+strconv.FormatUint(uint64(id), 10), quietKey)
	if term.Tmux {
		return ansi.TmuxPassthrough(seq)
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

// placed returns the options of an image the terminal stores under an ID as a PNG image sent in the
// sequence itself, with a virtual placement over cols by rows cells.
//
// Parameters:
//   - id: the image's ID.
//   - cols: the width of the placement in cells.
//   - rows: the height of the placement in cells.
//
// Returns:
//   - kitty.Options: the options.
func placed(id ID, cols, rows int) kitty.Options {
	// The options are set one by one and the rest are left zero, since the struct keeps a
	// deprecated field a literal would have to name.
	var opts kitty.Options

	opts.Action, opts.Quiet, opts.ID = kitty.TransmitAndPut, quiet, int(id)
	opts.Format, opts.Transmission = kitty.PNG, kitty.Direct
	opts.Columns, opts.Rows, opts.VirtualPlacement = cols, rows, true

	return opts
}

// fills reports whether a file is an opaque PNG image of exactly a placement's size, which the
// terminal shows as the placement's picture without fitting it or showing the cells through it.
//
// Parameters:
//   - file: the file.
//   - size: the size of the placement in the terminal's pixels.
//
// Returns:
//   - bool: whether the file is the placement's picture as it is.
func fills(file []byte, size image.Point) bool {
	cfg, err := png.DecodeConfig(bytes.NewReader(file))

	return err == nil && cfg.Width == size.X && cfg.Height == size.Y && cfg.ColorModel == color.RGBAModel
}
