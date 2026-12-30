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

// The Ogg and Vorbis comment structures that hold pictures, and limits on what a check reads of them.
const (
	// oggPageHead is the size of an Ogg page's fixed header, before its segment table.
	oggPageHead = 27
	// oggSegmentsAt is the offset of an Ogg page's segment count.
	oggSegmentsAt = 26
	// maxLacing is the lacing value of a segment that a packet continues past.
	maxLacing = 255
	// oggCommentPacket is the place of the comment header among a stream's packets.
	oggCommentPacket = 1
	// maxCommentPacket is the most of an Ogg stream's headers a check reads to reach its comments,
	// far past a comment header with cover art.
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

// hugePicture reports whether the comments of an Ogg stream have a picture that declares more bytes than
// the stream has for it. The tag reader would allocate them all.
//
// It puts the stream's first packets together up to its comment header. A stream cut short before the
// end of that header has no picture the tag reader reaches.
//
// Parameters:
//   - src: the stream, from its first page.
//
// Returns:
//   - bool: whether it does, or whether the comment header is too long to tell.
func hugePicture(src io.Reader) bool {
	var (
		packet []byte
		done   int
	)

	head := make([]byte, oggPageHead) //nolint:makezero // Filled by io.ReadFull, not append.

	for read := 0; read < maxCommentPacket; {
		_, err := io.ReadFull(src, head)
		if err != nil || !bytes.HasPrefix(head, []byte(header.OggMagic)) {
			return false
		}

		table := make([]byte, head[oggSegmentsAt]) //nolint:makezero // Filled by io.ReadFull, not append.

		_, err = io.ReadFull(src, table)
		if err != nil {
			return false
		}

		for _, lacing := range table {
			segment := make([]byte, lacing) //nolint:makezero // Filled by io.ReadFull, not append.

			_, err = io.ReadFull(src, segment)
			if err != nil {
				return false
			}

			packet, read = append(packet, segment...), read+int(lacing)

			if lacing == maxLacing {
				continue
			}

			if done == oggCommentPacket {
				return hugeInHeader(packet)
			}

			packet, done = nil, done+1
		}
	}

	return true
}

// hugeInHeader reports whether a comment header has a picture that declares more bytes than it has.
//
// Parameters:
//   - packet: the comment header, from its codec's magic.
//
// Returns:
//   - bool: whether it does.
func hugeInHeader(packet []byte) bool {
	for _, magic := range commentMagics {
		if list, ok := bytes.CutPrefix(packet, []byte(magic)); ok {
			return hugeInComments(list)
		}
	}

	return false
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
