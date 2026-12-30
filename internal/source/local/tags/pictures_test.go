// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package tags

import (
	"bytes"
	"encoding/base64"
	"encoding/binary"
	"testing"

	"github.com/stretchr/testify/assert"

	"github.com/nicholas-fedor/gofi/internal/audio/flactest"
	"github.com/nicholas-fedor/gofi/internal/audio/header"

	"github.com/nicholas-fedor/flac-decoder/metadata"
)

// pictureBlockOf returns a picture block.
//
// Parameters:
//   - kind: what the picture shows.
//   - mediaType: the picture's media type.
//   - declared: the data length the block declares.
//   - data: the picture's bytes.
//
// Returns:
//   - []byte: the block.
func pictureBlockOf(kind metadata.PictureType, mediaType string, declared int, data []byte) []byte {
	var block bytes.Buffer

	field := func(value uint32) { _ = binary.Write(&block, binary.BigEndian, value) }

	field(uint32(kind))
	field(uint32(len(mediaType)))
	block.WriteString(mediaType)
	field(0)

	for range pictureFields {
		field(1)
	}

	field(uint32(declared))
	block.Write(data)

	return block.Bytes()
}

// oggOf returns an Ogg stream whose first packet is an identification header and whose second,
// the comment header, is split across pages of at most perPage segments.
//
// Parameters:
//   - comments: the comment header.
//   - perPage: the most segments one page holds.
//
// Returns:
//   - []byte: the stream.
func oggOf(comments []byte, perPage int) []byte {
	var lacing []byte

	for left := len(comments); ; left -= maxLacing {
		if left < maxLacing {
			lacing = append(lacing, byte(left))

			break
		}

		lacing = append(lacing, maxLacing)
	}

	page := func(table, body []byte) []byte {
		head := make([]byte, oggPageHead, oggPageHead+len(table)+len(body))
		copy(head, header.OggMagic)
		head[oggSegmentsAt] = byte(len(table))

		return append(append(head, table...), body...)
	}

	ident := []byte("\x01vorbis-ident")
	stream := page([]byte{byte(len(ident))}, ident)

	for at := 0; len(lacing) > 0; {
		count := min(perPage, len(lacing))
		size := 0

		for _, value := range lacing[:count] {
			size += int(value)
		}

		stream = append(stream, page(lacing[:count], comments[at:at+size])...)
		lacing, at = lacing[count:], at+size
	}

	return stream
}

// TestHugePicture covers the pictures the tag reader would allocate more memory for than the file
// contains.
//
// They are in the comment header of an Ogg stream, across pages. It also covers the same pictures well
// formed and files that have no picture the reader reaches.
func TestHugePicture(t *testing.T) {
	t.Parallel()

	good := pictureBlockOf(metadata.PictureFrontCover, "image/png", 4, []byte("\x89PNG"))
	huge := pictureBlockOf(metadata.PictureFrontCover, "image/png", 1<<32-1, []byte("\x89PNG"))
	comment := func(block []byte) string { return "METADATA_BLOCK_PICTURE=" + base64.StdEncoding.EncodeToString(block) }
	vorbis := func(block []byte) []byte {
		return append([]byte("\x03vorbis"), flactest.VorbisComment("TITLE=x", comment(block)).Body...)
	}

	for name, tc := range map[string]struct {
		file []byte
		bad  bool
	}{
		"ogg comment":            {file: oggOf(vorbis(good), 1), bad: false},
		"ogg huge comment":       {file: oggOf(vorbis(huge), 1), bad: true},
		"opus huge comment":      {file: oggOf(append([]byte("OpusTags"), flactest.VorbisComment(comment(huge)).Body...), 2), bad: true},
		"ogg comment not base64": {file: oggOf(append([]byte("\x03vorbis"), flactest.VorbisComment("METADATA_BLOCK_PICTURE=!!").Body...), 1), bad: false},
		"mp3":                    {file: []byte("ID3\x04\x00\x00\x00\x00\x00\x00"), bad: false},
		"empty":                  {file: nil, bad: false},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()

			assert.Equal(t, tc.bad, hugePicture(bytes.NewReader(tc.file)))
		})
	}
}
