// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package mp4

import (
	"encoding/binary"
	"math"
)

// Box is where one box of an MP4 file lies.
type Box struct {
	// Type is the four-character type, such as "moov".
	Type string
	// Start is the offset of the box's body.
	Start int64
	// End is the offset of the first byte after the box.
	End int64
}

// Box headers. Each has a 32-bit size and then the type.
const (
	// HeaderSize is the size of the longest box header.
	HeaderSize = shortHeaderSize + largeSizeSize
	// FileType is the type of the box an MP4 file starts with.
	FileType = "ftyp"
	// typeAt is the offset of a box's type.
	typeAt = 4
	// shortHeaderSize is the size of a header without a 64-bit size.
	shortHeaderSize = 8
	// largeSizeSize is the size of the 64-bit size that can follow the type.
	largeSizeSize = 8
	// sizeLarge is the 32-bit size of a box with a 64-bit size.
	sizeLarge = 1
	// sizeToEnd is the 32-bit size of a box that runs to the end of its parent.
	sizeToEnd = 0
)

// Size returns the size of the box's body.
//
// Returns:
//   - int64: the size in bytes.
func (b Box) Size() int64 {
	return b.End - b.Start
}

// TypeOf returns the type of the box that a file or a part of one starts with.
//
// Parameters:
//   - head: the first bytes, at least 8 for a box.
//
// Returns:
//   - string: the type, which is any four bytes when the file is no MP4 file, or "" for too few bytes.
func TypeOf(head []byte) string {
	if len(head) < shortHeaderSize {
		return ""
	}

	return string(head[typeAt:shortHeaderSize])
}

// ParseBox parses the header of a box.
//
// Parameters:
//   - head: up to [HeaderSize] bytes or more from the box's start.
//   - pos: the offset of the box.
//   - end: the offset of the first byte after its parent.
//
// Returns:
//   - Box: the box, which ends after pos and not after end.
//   - bool: false when the header is cut short, or when the box's size does not fit its header or its parent.
func ParseBox(head []byte, pos, end int64) (Box, bool) {
	if len(head) < shortHeaderSize {
		return Box{}, false
	}

	size, headSize := int64(binary.BigEndian.Uint32(head)), int64(shortHeaderSize)

	switch size {
	case sizeLarge:
		if len(head) < HeaderSize {
			return Box{}, false
		}

		large := binary.BigEndian.Uint64(head[shortHeaderSize:])
		if large > math.MaxInt64 {
			return Box{}, false
		}

		size, headSize = int64(large), HeaderSize
	case sizeToEnd:
		size = end - pos
	default:
	}

	if size < headSize || size > end-pos {
		return Box{}, false
	}

	return Box{Type: TypeOf(head), Start: pos + headSize, End: pos + size}, true
}
