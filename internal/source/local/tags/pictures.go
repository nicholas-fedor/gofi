// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package tags

import (
	"bytes"
	"encoding/base64"
	"encoding/binary"
	"io"
	"strings"

	"github.com/nicholas-fedor/gofi/internal/audio/header"
)

// The Vorbis comment structures that hold pictures, and the limit on what a check reads of a file.
const (
	// maxCommentPacket is the most of an Ogg file a check reads to reach its comments, far past a
	// comment header with cover art.
	maxCommentPacket = 32 << 20
	// pictureKey names the Vorbis comment that holds a picture block, in base64.
	pictureKey = "metadata_block_picture"
	// pictureFields counts the 32-bit fields of a picture block after its description and before
	// its data length. They are width, height, color depth, and colors used.
	pictureFields = 4
	// fieldSize is the size of one 32-bit field.
	fieldSize = 4
)

// commentMagics start the comment header of each Ogg codec whose comments the tag reader reads.
var commentMagics = []string{"\x03vorbis", "OpusTags"}

// hugePicture reports whether the comments of an Ogg file have a picture that declares more bytes than
// the file has for it. The tag reader would allocate them all.
//
// It checks the comment header the tag reader takes, which is the first packet of any stream in the file
// that starts as one. A file cut short before the end of that header has no picture the tag reader
// reaches.
//
// Parameters:
//   - src: the file, from its first page.
//
// Returns:
//   - bool: whether it does, or whether the comment header is too far in to tell.
func hugePicture(src io.Reader) bool {
	// The unfinished packet of each stream, by its number.
	unfinished := make(map[uint32][]byte)

	for read := 0; read < maxCommentPacket; {
		page, err := header.ReadOggPage(src)
		if err != nil {
			return false
		}

		read += page.Length

		// A page that does not continue a packet drops the unfinished one.
		var packet []byte

		if page.ContinuesPacket() {
			packet = unfinished[page.Serial]
		}

		for segment, ends := range page.Segments() {
			packet = append(packet, segment...)

			if !ends {
				continue
			}

			if list, found := commentList(packet); found {
				return hugeInComments(list)
			}

			packet = nil
		}

		unfinished[page.Serial] = packet
	}

	return true
}

// commentList returns the comments in a packet.
//
// Parameters:
//   - packet: the packet.
//
// Returns:
//   - []byte: the comments, after the codec's magic.
//   - bool: whether the packet is a comment header.
func commentList(packet []byte) ([]byte, bool) {
	for _, magic := range commentMagics {
		if list, ok := bytes.CutPrefix(packet, []byte(magic)); ok {
			return list, true
		}
	}

	return nil, false
}

// hugeInComments reports whether a list of Vorbis comments has a picture that declares more bytes than
// it has. A list cut short has no picture the tag reader reaches past the cut.
//
// Parameters:
//   - list: the comments, which are the vendor, the count, and each comment, all with their
//     lengths.
//
// Returns:
//   - bool: whether it does.
func hugeInComments(list []byte) bool {
	_, rest, ok := lengthPrefixed(list)
	if !ok || len(rest) < fieldSize {
		return false
	}

	count := binary.LittleEndian.Uint32(rest)

	rest = rest[fieldSize:]

	for range count {
		var comment []byte

		comment, rest, ok = lengthPrefixed(rest)
		if !ok {
			return false
		}

		key, value, found := strings.Cut(string(comment), "=")
		if !found || !strings.EqualFold(key, pictureKey) {
			continue
		}

		block, err := base64.StdEncoding.DecodeString(value)
		if err == nil && hugeBlock(block) {
			return true
		}
	}

	return false
}

// hugeBlock reports whether a picture block declares more bytes of data than it has. A block cut short
// before its data length has no picture the tag reader reaches.
//
// Parameters:
//   - block: the picture block.
//
// Returns:
//   - bool: whether it does.
func hugeBlock(block []byte) bool {
	// The picture type comes first, and then the media type and the description, each with its
	// length.
	if len(block) < fieldSize {
		return false
	}

	rest := block[fieldSize:]

	for range 2 {
		if len(rest) < fieldSize {
			return false
		}

		length := binary.BigEndian.Uint32(rest)
		if int64(length) > int64(len(rest)-fieldSize) {
			return false
		}

		rest = rest[fieldSize+int(length):]
	}

	if len(rest) < (pictureFields+1)*fieldSize {
		return false
	}

	declared := binary.BigEndian.Uint32(rest[pictureFields*fieldSize:])

	return int64(declared) > int64(len(rest)-(pictureFields+1)*fieldSize)
}

// lengthPrefixed takes a Vorbis comment field off the front of data. The field is a little-endian
// 32-bit length and then that many bytes.
//
// Parameters:
//   - data: the bytes.
//
// Returns:
//   - field: the field.
//   - rest: what follows it.
//   - ok: whether data holds the whole field.
//
//nolint:nonamedreturns // Same-type returns need names.
func lengthPrefixed(data []byte) (field, rest []byte, ok bool) {
	if len(data) < fieldSize {
		return nil, nil, false
	}

	length := binary.LittleEndian.Uint32(data)
	if int64(length) > int64(len(data)-fieldSize) {
		return nil, nil, false
	}

	end := fieldSize + int(length)

	return data[fieldSize:end], data[end:], true
}
