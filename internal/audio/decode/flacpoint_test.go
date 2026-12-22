// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package decode

import (
	"bufio"
	"bytes"
	"encoding/binary"
	"io"
	"testing"

	"github.com/mewkiz/flac/meta"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// TestFLACPoint covers which start of a FLAC stream gives the sample of its first frame. That is a
// STREAMINFO block and then a seek table of the first frame alone.
func TestFLACPoint(t *testing.T) {
	t.Parallel()

	// start returns the start of a stream whose second metadata block has a header and one seek point.
	start := func(header uint32, sample, offset uint64) []byte {
		head := append([]byte("fLaC"), make([]byte, 4+34)...)
		head = binary.BigEndian.AppendUint32(head, header)
		head = binary.BigEndian.AppendUint64(head, sample)
		head = binary.BigEndian.AppendUint64(head, offset)

		return append(head, 0x10, 0)
	}

	const table = 0x83_00_00_12

	tests := map[string]struct {
		head []byte
		want int64
	}{
		"the first frame": {head: start(table, 40_960, 0), want: 40_960},
		"a later frame":   {head: start(table, 40_960, 512), want: 0},
		"placeholder":     {head: start(table, meta.PlaceholderPoint, 0), want: 0},
		"several points":  {head: start(0x83_00_00_24, 40_960, 0), want: 0},
		"another block":   {head: start(0x81_00_00_12, 40_960, 0), want: 0},
		"another format":  {head: append([]byte("RIFF"), start(table, 40_960, 0)[4:]...), want: 0},
		"cut short":       {head: start(table, 40_960, 0)[:50], want: 0},
		"nothing":         {head: nil, want: 0},
	}

	for name, tt := range tests {
		t.Run(name, func(t *testing.T) {
			t.Parallel()

			src := bufio.NewReader(bytes.NewReader(tt.head))
			assert.Equal(t, tt.want, flacPoint(src))

			rest, err := io.ReadAll(src)
			require.NoError(t, err)
			assert.Equal(t, append([]byte{}, tt.head...), rest, "the bytes stay in place")
		})
	}
}
