// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package tags

import (
	"bytes"
	"encoding/base64"
	"encoding/binary"
	"slices"
	"strings"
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

// The layout of an Ogg page, after RFC 3533.
const (
	// oggPageHead is the size of a page's header before its segment table.
	oggPageHead = 27
	// oggFlagsAt is the offset of the page's flags.
	oggFlagsAt = 5
	// oggContinued flags a page that starts with the rest of the packet before it.
	oggContinued = 0x01
	// oggSerialAt is the offset of the number of the page's stream.
	oggSerialAt = 14
	// oggSegmentsAt is the offset of the page's segment count.
	oggSegmentsAt = 26
	// maxLacing is the size of a segment that a packet continues past.
	maxLacing = 255
)

// oggIdent is the identification header at the start of the test streams.
const oggIdent = "\x01vorbis-ident"

// oggPageOf returns an Ogg page without a checksum.
//
// Parameters:
//   - serial: the number of the page's stream, below 256.
//   - flags: the page's flags.
//   - table: the lacing values.
//   - body: the segments.
//
// Returns:
//   - []byte: the page.
func oggPageOf(serial, flags byte, table, body []byte) []byte {
	head := make([]byte, oggPageHead, oggPageHead+len(table)+len(body))
	copy(head, header.OggMagic)
	head[oggFlagsAt] = flags
	head[oggSerialAt] = serial
	head[oggSegmentsAt] = byte(len(table))

	return append(append(head, table...), body...)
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

	stream := oggPageOf(0, 0, []byte{byte(len(oggIdent))}, []byte(oggIdent))
	flags := byte(0)

	for at := 0; len(lacing) > 0; {
		count := min(perPage, len(lacing))
		size := 0

		for _, value := range lacing[:count] {
			size += int(value)
		}

		stream = append(stream, oggPageOf(0, flags, lacing[:count], comments[at:at+size])...)
		lacing, at, flags = lacing[count:], at+size, oggContinued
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

	// firstPage is the size of a stream's first page, which has only its identification header.
	const firstPage = oggPageHead + 1 + len(oggIdent)

	hugeStream := oggOf(vorbis(huge), maxLacing)
	junk := bytes.Repeat([]byte("x"), maxLacing)
	latePacket := slices.Concat(oggPageOf(0, 0, []byte{4}, []byte("junk")), hugeStream)
	firstPacket := hugeStream[firstPage:]
	abandoned := slices.Concat(hugeStream[:firstPage], oggPageOf(0, 0, []byte{maxLacing}, junk), firstPacket)

	// Another stream's page sits between the two pages of the comment header.
	padded := append([]byte("\x03vorbis"),
		flactest.VorbisComment("TITLE="+strings.Repeat("x", maxLacing), comment(huge)).Body...)
	split := oggOf(padded, 1)
	secondPage := firstPage + oggPageHead + 1 + maxLacing
	interleaved := slices.Concat(split[:secondPage], oggPageOf(1, 0, []byte{4}, []byte("junk")), split[secondPage:])

	for name, tc := range map[string]struct {
		file []byte
		bad  bool
	}{
		"ogg comment":                                 {file: oggOf(vorbis(good), 1), bad: false},
		"ogg huge comment":                            {file: oggOf(vorbis(huge), 1), bad: true},
		"ogg huge comment in the first packet":        {file: firstPacket, bad: true},
		"ogg huge comment in a later packet":          {file: latePacket, bad: true},
		"ogg huge comment after an unfinished packet": {file: abandoned, bad: true},
		"ogg huge comment around another stream":      {file: interleaved, bad: true},
		"opus huge comment":                           {file: oggOf(append([]byte("OpusTags"), flactest.VorbisComment(comment(huge)).Body...), 2), bad: true},
		"ogg comment not base64":                      {file: oggOf(append([]byte("\x03vorbis"), flactest.VorbisComment("METADATA_BLOCK_PICTURE=!!").Body...), 1), bad: false},
		"mp3":                                         {file: []byte("ID3\x04\x00\x00\x00\x00\x00\x00"), bad: false},
		"empty":                                       {file: nil, bad: false},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()

			assert.Equal(t, tc.bad, hugePicture(bytes.NewReader(tc.file)))
		})
	}
}
