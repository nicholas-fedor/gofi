// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package youtube

import (
	"encoding/binary"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// TestParseMP4 covers a fragmented MP4 file laid out as YouTube's M4A audio: the header ends with
// its moov box, and its sidx lists fragments that each start with a moof box, from time 0
// upwards.
func TestParseMP4(t *testing.T) {
	t.Parallel()

	data := fixture(t, "dash.m4a")

	index, ok := parseMP4(data[:headBytes])
	require.True(t, ok)

	// The ftyp box takes the first 32 bytes, and the moov box follows it.
	assert.Equal(t, "moov", string(data[36:40]))
	assert.Equal(t, 32+int(binary.BigEndian.Uint32(data[32:])), index.header)
	require.Greater(t, len(index.frags), 5)
	assert.Equal(t, time.Duration(0), index.frags[0].at)

	for i, frag := range index.frags {
		assert.Equal(t, "moof", string(data[frag.pos+4:frag.pos+8]), "fragment %d starts with moof", i)

		if i > 0 {
			assert.Greater(t, frag.at, index.frags[i-1].at)
		}
	}
}

// TestParseMP4Refuses covers MP4 bytes without a sidx box, and bytes that are no MP4 file.
func TestParseMP4Refuses(t *testing.T) {
	t.Parallel()

	moov := box("moov", make([]byte, 16))
	_, ok := parseMP4(append(box("ftyp", []byte("isom")), append(moov, box("mdat", nil)...)...))
	assert.False(t, ok)

	_, ok = parseMP4(fixture(t, "dash.webm")[:4096])
	assert.False(t, ok)
}

// TestReadSidx covers a version 1 sidx with 64-bit times, and one whose reference points at
// another sidx, which gofi does not follow.
func TestReadSidx(t *testing.T) {
	t.Parallel()

	body := []byte{1, 0, 0, 0}
	body = binary.BigEndian.AppendUint32(body, 1)
	body = binary.BigEndian.AppendUint32(body, 1000)
	body = binary.BigEndian.AppendUint64(body, 500)
	body = binary.BigEndian.AppendUint64(body, 10)
	body = append(body, 0, 0, 0, 2)

	for _, ref := range [][2]uint32{{100, 2000}, {200, 3000}} {
		body = binary.BigEndian.AppendUint32(body, ref[0])
		body = binary.BigEndian.AppendUint32(body, ref[1])
		body = binary.BigEndian.AppendUint32(body, 0x90000000)
	}

	assert.Equal(t, []cuePoint{
		{at: 500 * time.Millisecond, pos: 1010},
		{at: 2500 * time.Millisecond, pos: 1110},
	}, readSidx(body, 1000))

	binary.BigEndian.PutUint32(body[32:], refTypeBit|100)
	assert.Nil(t, readSidx(body, 1000))
	assert.Nil(t, readSidx(body[:20], 1000))
}

// box builds an MP4 box.
//
// Parameters:
//   - kind: the box type.
//   - body: its body.
//
// Returns:
//   - []byte: the box.
func box(kind string, body []byte) []byte {
	out := binary.BigEndian.AppendUint32(nil, uint32(boxHeader+len(body)))

	return append(append(out, kind...), body...)
}
