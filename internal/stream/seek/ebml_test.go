// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package seek

import (
	"testing"

	"github.com/stretchr/testify/assert"
)

// TestReadElement covers reading an element's ID and size. The IDs have one byte and four bytes,
// and the sizes have each length or are unknown. It also covers bytes that an element cannot be
// read from.
func TestReadElement(t *testing.T) {
	t.Parallel()

	// cases lists bytes with the element they start with, or that they hold none.
	cases := []struct {
		name string
		data []byte
		want ebml
		ok   bool
	}{
		{name: "short", data: []byte{0xBB, 0x83, 1, 2, 3}, want: ebml{id: 0xBB, start: 0, data: 2, size: 3}, ok: true},
		{
			name: "segment, size unknown",
			data: []byte{0x18, 0x53, 0x80, 0x67, 0x01, 0xFF, 0xFF, 0xFF, 0xFF, 0xFF, 0xFF, 0xFF},
			want: ebml{id: idSegment, start: 0, data: 12, size: -1}, ok: true,
		},
		{name: "two-byte size", data: []byte{0xEC, 0x40, 0x10}, want: ebml{id: 0xEC, start: 0, data: 3, size: 16}, ok: true},
		{name: "cut ID", data: []byte{0x1A, 0x45}, ok: false},
		{name: "zero byte", data: []byte{0x00, 0x81}, ok: false},
		{name: "no size", data: []byte{0xBB}, ok: false},
		{name: "empty", data: nil, ok: false},
	}

	for _, tc := range cases {
		got, ok := readElement(tc.data, 0)

		assert.Equal(t, tc.ok, ok, tc.name)

		if tc.ok {
			assert.Equal(t, tc.want, got, tc.name)
		}
	}
}

// TestChildren covers reading a master element's children, stopping at one that does not fit.
func TestChildren(t *testing.T) {
	t.Parallel()

	data := []byte{0xB3, 0x81, 0x07, 0xF1, 0x82, 0x01, 0x00, 0xF7, 0x85, 1}

	assert.Equal(t, []ebml{
		{id: 0xB3, start: 0, data: 2, size: 1},
		{id: 0xF1, start: 3, data: 5, size: 2},
	}, children(data))
}

// TestReadUint covers big-endian integers up to eight bytes, and one too large for an int.
func TestReadUint(t *testing.T) {
	t.Parallel()

	assert.Zero(t, readUint(nil))
	assert.Equal(t, 0x0F4240, readUint([]byte{0x0F, 0x42, 0x40}))
	assert.Equal(t, 1<<56, readUint([]byte{1, 0, 0, 0, 0, 0, 0, 0}))
	assert.Equal(t, -1, readUint([]byte{0x80, 0, 0, 0, 0, 0, 0, 0}))
	assert.Equal(t, -1, readUint(make([]byte, 9)))
}

// TestIDLength covers the length of IDs of one to four bytes.
func TestIDLength(t *testing.T) {
	t.Parallel()

	assert.Equal(t, 1, idLength(idCuePoint))
	assert.Equal(t, 2, idLength(idSeek))
	assert.Equal(t, 3, idLength(idTimecodeScale))
	assert.Equal(t, 4, idLength(idSegment))
}
