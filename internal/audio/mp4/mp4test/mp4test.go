// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package mp4test

import (
	"encoding/binary"
	"slices"
)

// The sizes of box headers.
const (
	// headerSize is the size of a header with a 32-bit size.
	headerSize = 8
	// largeHeaderSize is the size of a header with a 64-bit size.
	largeHeaderSize = 16
)

// Box returns an MP4 box.
//
// Parameters:
//   - kind: the box's type, which has four characters.
//   - parts: the parts of its body.
//
// Returns:
//   - []byte: the box.
func Box(kind string, parts ...[]byte) []byte {
	body := slices.Concat(parts...)
	size := uint32(headerSize + len(body)) //nolint:gosec // A test's box is small.

	return slices.Concat(binary.BigEndian.AppendUint32(nil, size), []byte(kind), body)
}

// LargeBox returns an MP4 box with a 64-bit size.
//
// Parameters:
//   - kind: the box's type, which has four characters.
//   - body: its body.
//
// Returns:
//   - []byte: the box.
func LargeBox(kind string, body []byte) []byte {
	head := append(binary.BigEndian.AppendUint32(nil, 1), kind...)
	size := uint64(largeHeaderSize + len(body))

	return append(binary.BigEndian.AppendUint64(head, size), body...)
}
