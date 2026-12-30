// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package mp4

import (
	"math"
	"testing"

	"github.com/stretchr/testify/assert"
)

// TestParseBox covers the sizes a box header can give. A box has to fit its parent and be no smaller than
// its own header.
func TestParseBox(t *testing.T) {
	t.Parallel()

	for name, tt := range map[string]struct {
		head string
		want Box
		pos  int64
		end  int64
		ok   bool
	}{
		"32-bit size":                  {head: "\x00\x00\x00\x0cftypisom", pos: 10, end: 100, want: Box{Type: FileType, Start: 18, End: 22}, ok: true},
		"no body":                      {head: "\x00\x00\x00\x08free", pos: 10, end: 18, want: Box{Type: "free", Start: 18, End: 18}, ok: true},
		"64-bit size":                  {head: "\x00\x00\x00\x01mdat\x00\x00\x00\x00\x00\x00\x00\x28", pos: 10, end: 100, want: Box{Type: "mdat", Start: 26, End: 50}, ok: true},
		"to the end":                   {head: "\x00\x00\x00\x00mdat", pos: 10, end: 100, want: Box{Type: "mdat", Start: 18, End: 100}, ok: true},
		"past its parent":              {head: "\x00\x00\x00\x0cftypisom", pos: 10, end: 21},
		"inside its header":            {head: "\x00\x00\x00\x07ftyp", pos: 10, end: 100},
		"64-bit size in its header":    {head: "\x00\x00\x00\x01mdat\x00\x00\x00\x00\x00\x00\x00\x0c", pos: 10, end: 100},
		"64-bit size cut":              {head: "\x00\x00\x00\x01mdat\x00\x00", pos: 10, end: 100},
		"64-bit size above an integer": {head: "\x00\x00\x00\x01mdat\xff\xff\xff\xff\xff\xff\xff\xff", pos: 10, end: math.MaxInt64},
		"64-bit size above an integer at the start of a file": {
			head: "\x00\x00\x00\x01mdat\x80\x00\x00\x00\x00\x00\x00\x00", pos: 0, end: math.MaxInt64,
		},
		"cut":   {head: "\x00\x00\x00\x0cfty", pos: 10, end: 100},
		"empty": {head: "", pos: 10, end: 100},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()

			found, ok := ParseBox([]byte(tt.head), tt.pos, tt.end)

			assert.Equal(t, tt.ok, ok)
			assert.Equal(t, tt.want, found)
			assert.Equal(t, tt.want.End-tt.want.Start, found.Size())
		})
	}
}

// TestTypeOf covers the start of a file, and each start too short for a box.
func TestTypeOf(t *testing.T) {
	t.Parallel()

	const head = "\x00\x00\x00\x0cftypisom"

	assert.Equal(t, FileType, TypeOf([]byte(head)))

	for size := range shortHeaderSize {
		assert.Empty(t, TypeOf([]byte(head[:size])), "%d bytes", size)
	}
}
