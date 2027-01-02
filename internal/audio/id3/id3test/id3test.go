// Copyright (c) Nicholas Fedor 2027 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package id3test

import (
	"encoding/binary"
	"slices"
)

// The major versions whose frame headers differ from those of ID3v2.3.
const (
	// version2 is ID3v2.2.
	version2 = 2
	// version4 is ID3v2.4.
	version4 = 4
)

// Tag returns an ID3v2 tag.
//
// Parameters:
//   - version: the major version.
//   - flags: the tag's flags.
//   - parts: what follows the header, such as frames.
//
// Returns:
//   - []byte: the tag.
func Tag(version, flags byte, parts ...[]byte) []byte {
	body := slices.Concat(parts...)

	return slices.Concat([]byte{'I', 'D', '3', version, 0, flags}, syncsafe(len(body)), body)
}

// Frame returns a frame of an ID3v2 tag.
//
// Parameters:
//   - version: the tag's major version.
//   - id: the frame's ID, which has three characters in ID3v2.2 and four in later versions.
//   - flags: the flags that say how the content is stored. ID3v2.2 has none.
//   - body: the content.
//
// Returns:
//   - []byte: the frame.
func Frame(version byte, id string, flags byte, body string) []byte {
	size := binary.BigEndian.AppendUint32(nil, uint32(len(body))) //nolint:gosec // A test's frame is small.

	switch version {
	case version2:
		return slices.Concat([]byte(id), size[1:], []byte(body))
	case version4:
		size = syncsafe(len(body))
	default:
	}

	return slices.Concat([]byte(id), size, []byte{0, flags}, []byte(body))
}

// syncsafe encodes a syncsafe integer, whose bytes have seven bits each.
//
// Parameters:
//   - value: the integer, below 2^28.
//
// Returns:
//   - []byte: the four bytes.
func syncsafe(value int) []byte {
	const mask = 0x7f

	return []byte{byte(value >> 21 & mask), byte(value >> 14 & mask), byte(value >> 7 & mask), byte(value & mask)}
}
