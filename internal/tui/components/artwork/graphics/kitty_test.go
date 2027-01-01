// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package graphics

import (
	"bytes"
	"encoding/base64"
	"image"
	"image/color"
	"image/png"
	"strings"
	"testing"

	"github.com/charmbracelet/x/ansi"
	"github.com/charmbracelet/x/ansi/kitty"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// stringEnd ends a kitty graphics command.
const stringEnd = "\x1b\\"

// chunk is one kitty graphics command of an upload, with its options and its base64 payload.
type chunk struct {
	// opts are the command's options.
	opts string
	// payload is the command's payload.
	payload string
}

// chunks splits an upload into its kitty graphics commands.
//
// Parameters:
//   - t: the test.
//   - upload: the upload, outside tmux.
//
// Returns:
//   - []chunk: the commands, in order.
func chunks(t *testing.T, upload string) []chunk {
	t.Helper()

	var out []chunk

	for cmd := range strings.SplitAfterSeq(upload, stringEnd) {
		if cmd != "" {
			out = append(out, parseCommand(t, cmd))
		}
	}

	return out
}

// parseCommand splits one kitty graphics command into its options and payload.
//
// Parameters:
//   - t: the test.
//   - cmd: the command, from APC G to ST.
//
// Returns:
//   - chunk: the command.
func parseCommand(t *testing.T, cmd string) chunk {
	t.Helper()

	require.True(t, strings.HasPrefix(cmd, "\x1b_G"), "%q", cmd)
	require.True(t, strings.HasSuffix(cmd, stringEnd), "%q", cmd)

	body := strings.TrimSuffix(strings.TrimPrefix(cmd, "\x1b_G"), stringEnd)
	opts, payload, _ := strings.Cut(body, ";")

	return chunk{opts: opts, payload: payload}
}

// picture returns an opaque picture whose pixels change too much to compress well, which makes its
// PNG take several chunks.
//
// Parameters:
//   - width: its width in pixels.
//   - height: its height in pixels.
//
// Returns:
//   - *image.RGBA: the picture.
func picture(width, height int) *image.RGBA {
	img := image.NewRGBA(image.Rect(0, 0, width, height))
	for y := range height {
		for x := range width {
			n := uint32(x*7919 ^ y*104729)
			img.SetRGBA(x, y, color.RGBA{R: uint8(n), G: uint8(n >> 8), B: uint8(n >> 16), A: 0xFF})
		}
	}

	return img
}

// assertUpload checks an upload's commands:
//   - the first gives the image's ID, its placement over cols by rows cells, and the PNG format.
//   - every command but the last says more follow.
//   - every command turns off the terminal's answers, failures included.
//   - the payloads join into the picture.
//
// Parameters:
//   - t: the test.
//   - cmds: the upload's commands.
//   - id: the image's ID.
//   - want: the picture.
func assertUpload(t *testing.T, cmds []chunk, id ID, want *image.RGBA) {
	t.Helper()

	require.Greater(t, len(cmds), 1, "a picture this size takes chunks")

	var opts kitty.Options

	require.NoError(t, opts.UnmarshalText([]byte(cmds[0].opts)))
	assert.Equal(t, byte(kitty.TransmitAndPut), opts.Action)
	assert.Equal(t, int(id), opts.ID)
	assert.Equal(t, kitty.PNG, opts.Format)
	assert.True(t, opts.VirtualPlacement)
	assert.Equal(t, 16, opts.Columns)
	assert.Equal(t, 8, opts.Rows)

	var data strings.Builder

	for i, cmd := range cmds {
		last := i == len(cmds)-1
		assert.Equal(t, !last, strings.Contains(cmd.opts, "m=1"), "chunk %d", i)
		assert.Contains(t, strings.Split(cmd.opts, ","), "q=2", "chunk %d", i)
		data.WriteString(cmd.payload)
	}

	raw, err := base64.StdEncoding.DecodeString(data.String())
	require.NoError(t, err)

	got, err := png.Decode(bytes.NewReader(raw))
	require.NoError(t, err)
	assert.Equal(t, want.Bounds(), got.Bounds())
	assert.Equal(t, want.At(7, 9), got.At(7, 9))
}

// assertWrapped checks that an upload inside tmux is the one outside it, with each command in a
// passthrough of its own.
//
// Parameters:
//   - t: the test.
//   - plain: the upload outside tmux.
//   - muxed: the upload inside tmux.
func assertWrapped(t *testing.T, plain, muxed string) {
	t.Helper()

	var want strings.Builder

	for cmd := range strings.SplitAfterSeq(plain, stringEnd) {
		if cmd != "" {
			want.WriteString(ansi.TmuxPassthrough(cmd))
		}
	}

	assert.Equal(t, want.String(), muxed)
}

// TestUpload covers an upload outside tmux. The picture goes as PNG in chunks, placed virtually
// over the tile's cells under the image's ID.
func TestUpload(t *testing.T) {
	t.Parallel()

	img := picture(160, 160)

	upload, err := Upload(0x123456, img, 16, 8, Terminal{Tmux: false, Hidden: false})
	require.NoError(t, err)

	assertUpload(t, chunks(t, upload), 0x123456, img)
}

// TestUploadInTmux covers an upload inside tmux, where each chunk passes through on its own.
func TestUploadInTmux(t *testing.T) {
	t.Parallel()

	img := picture(160, 160)

	plain, err := Upload(42, img, 16, 8, Terminal{Tmux: false, Hidden: false})
	require.NoError(t, err)

	muxed, err := Upload(42, img, 16, 8, Terminal{Tmux: true, Hidden: false})
	require.NoError(t, err)

	assertWrapped(t, plain, muxed)
}

// TestUploadPicture covers a PNG file sent as it is:
//   - an opaque file of the placement's size goes in chunks that join into the same bytes, placed
//     virtually over the tile's cells under the image's ID.
//   - inside tmux each chunk passes through on its own.
//   - a file that fits one chunk says nothing of chunks.
//   - a file of another size, one that is not opaque, and bytes that are no PNG image have to be
//     drawn first.
func TestUploadPicture(t *testing.T) {
	t.Parallel()

	encode := func(img image.Image) []byte {
		var file bytes.Buffer

		require.NoError(t, png.Encode(&file, img))

		return file.Bytes()
	}
	joined := func(cmds []chunk) []byte {
		var data strings.Builder

		for _, cmd := range cmds {
			data.WriteString(cmd.payload)
		}

		raw, err := base64.StdEncoding.DecodeString(data.String())
		require.NoError(t, err)

		return raw
	}

	img := picture(160, 160)
	file := encode(img)
	size := image.Pt(160, 160)

	upload, ok := UploadPicture(0x123456, file, size, 16, 8, Terminal{Tmux: false, Hidden: false})
	require.True(t, ok)

	cmds := chunks(t, upload)
	assertUpload(t, cmds, 0x123456, img)
	assert.Equal(t, file, joined(cmds), "the file's own bytes are sent")
	assert.Contains(t, cmds[len(cmds)-1].opts, "m=0", "the last chunk says none follow")

	muxed, ok := UploadPicture(0x123456, file, size, 16, 8, Terminal{Tmux: true, Hidden: false})
	require.True(t, ok)
	assertWrapped(t, upload, muxed)

	plain := image.NewRGBA(image.Rect(0, 0, 160, 160))
	for i := 3; i < len(plain.Pix); i += 4 {
		plain.Pix[i] = 0xFF
	}

	upload, ok = UploadPicture(7, encode(plain), size, 16, 8, Terminal{Tmux: false, Hidden: false})
	require.True(t, ok)

	one := chunks(t, upload)
	require.Len(t, one, 1, "a plain picture fits one chunk")
	assert.NotContains(t, one[0].opts, "m=")

	_, ok = UploadPicture(7, file, image.Pt(144, 152), 16, 8, Terminal{Tmux: false, Hidden: false})
	assert.False(t, ok, "a file of another size is drawn first")

	seeThrough := picture(160, 160)
	seeThrough.Pix[3] = 0x80

	_, ok = UploadPicture(7, encode(seeThrough), size, 16, 8, Terminal{Tmux: false, Hidden: false})
	assert.False(t, ok, "a file that is not opaque is drawn first")

	_, ok = UploadPicture(7, []byte("no image"), size, 16, 8, Terminal{Tmux: false, Hidden: false})
	assert.False(t, ok)
}

// TestDelete covers deleting an image and its data without an answer from the terminal, and passing
// the delete through tmux.
func TestDelete(t *testing.T) {
	t.Parallel()

	plain := Delete(0x123456, Terminal{Tmux: false, Hidden: false})
	assert.Equal(t, "\x1b_Ga=d,d=I,i=1193046,q=2\x1b\\", plain)
	assert.Equal(t, ansi.TmuxPassthrough(plain), Delete(0x123456, Terminal{Tmux: true, Hidden: false}))
}

// TestPlaceholder covers a placeholder cell. It is one cell wide as both the canvas and the
// renderer measure it, and encodes its row and then its column.
func TestPlaceholder(t *testing.T) {
	t.Parallel()

	cell := Placeholder(3, 11)

	assert.Equal(t, string(kitty.Placeholder)+string(kitty.Diacritic(3))+string(kitty.Diacritic(11)), cell)
	assert.Equal(t, 1, ansi.StringWidth(cell))
	assert.Equal(t, 1, ansi.WcWidth.StringWidth(cell))

	cluster, width := ansi.FirstGraphemeCluster(cell, ansi.GraphemeWidth)
	assert.Equal(t, cell, cluster, "one grapheme")
	assert.Equal(t, 1, width)
}

// TestIDColor covers an ID's color, which is opaque, with its three low bytes as red, green, and
// blue. An SGR sequence has them as they are.
func TestIDColor(t *testing.T) {
	t.Parallel()

	r, g, b, a := ID(0x123456).RGBA()
	assert.Equal(t, []uint32{0x1212, 0x3434, 0x5656, 0xFFFF}, []uint32{r, g, b, a})

	assert.Equal(t, "\x1b[38;2;18;52;86m", ansi.NewStyle().ForegroundColor(ID(0x123456)).String())
}
