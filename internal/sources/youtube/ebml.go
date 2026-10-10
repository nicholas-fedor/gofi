// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package youtube

// ebml is one element of a WebM file, which is EBML: each element is a variable-length ID, a
// variable-length size, and its data.
type ebml struct {
	// id is the element ID, with its length marker.
	id int
	// start is where the element starts.
	start int
	// data is where its data starts.
	data int
	// size is its data's length, or -1 for an unknown length.
	size int
}

// The limits of EBML's integers.
const (
	// maxVint is the longest variable-length integer, and the longest unsigned integer gofi
	// reads.
	maxVint = 8
	// vintBits is how many bits of each byte of a variable-length integer hold its value.
	vintBits = 7
	// byteBits is the bits in a byte.
	byteBits = 8
	// topBit is the top bit of a byte, which marks a one-byte integer and which an eight-byte
	// unsigned integer must leave clear to fit an int.
	topBit = 0x80
)

// children reads the elements of a master element's data, stopping at the first that does not
// fit.
//
// Parameters:
//   - data: the master element's data.
//
// Returns:
//   - []ebml: the children, whose positions count from the start of data.
func children(data []byte) []ebml {
	var found []ebml

	for at := 0; at < len(data); {
		child, ok := readElement(data, at)
		if !ok || child.size < 0 || child.size > len(data)-child.data {
			break
		}

		found = append(found, child)
		at = child.data + child.size
	}

	return found
}

// readElement reads the ID and size of the element at a position. A size whose value bits are
// all set marks an unknown length.
//
// Parameters:
//   - data: the bytes.
//   - at: where the element starts.
//
// Returns:
//   - ebml: the element.
//   - bool: whether a whole ID and size lie there.
func readElement(data []byte, at int) (ebml, bool) {
	id, idLen, ok := readVint(data, at)
	if !ok {
		return ebml{}, false
	}

	marked, sizeLen, ok := readVint(data, at+idLen)
	if !ok {
		return ebml{}, false
	}

	marker := 1 << (vintBits * sizeLen)

	size := marked - marker
	if size == marker-1 {
		size = -1
	}

	return ebml{id: id, start: at, data: at + idLen + sizeLen, size: size}, true
}

// readVint reads one of EBML's variable-length integers with its length marker, as element IDs
// keep it. A size drops the marker, the bit [vintBits] times its length up.
//
// Parameters:
//   - data: the bytes.
//   - at: where the integer starts.
//
// Returns:
//   - value: the value with its marker.
//   - length: its length in bytes.
//   - ok: whether a whole integer lies there.
//
//nolint:nonamedreturns // Same-type returns need names.
func readVint(data []byte, at int) (value, length int, ok bool) {
	if at < 0 || at >= len(data) || data[at] == 0 {
		return 0, 0, false
	}

	first, length := data[at], 1

	for mask := byte(topBit); first&mask == 0; mask >>= 1 {
		length++
	}

	if length > maxVint || length > len(data)-at {
		return 0, 0, false
	}

	value = int(first)
	for _, b := range data[at+1 : at+length] {
		value = value<<byteBits | int(b)
	}

	return value, length, true
}

// idLength returns the length in bytes of an element ID with its marker.
//
// Parameters:
//   - id: the ID.
//
// Returns:
//   - int: its length.
func idLength(id int) int {
	length := 1
	for id >>= byteBits; id > 0; id >>= byteBits {
		length++
	}

	return length
}

// readUint reads a big-endian unsigned integer.
//
// Parameters:
//   - data: the bytes.
//
// Returns:
//   - int: the value, or -1 for one that does not fit an int.
func readUint(data []byte) int {
	if len(data) > maxVint || (len(data) == maxVint && data[0] >= topBit) {
		return -1
	}

	value := 0
	for _, b := range data {
		value = value<<byteBits | int(b)
	}

	return value
}
