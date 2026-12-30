// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package seek

import (
	"encoding/binary"
	"math"
	"slices"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/internal/audio/mp4/mp4test"
)

// TestParseMP4 covers a fragmented MP4 file laid out as YouTube's M4A audio, whose header ends with
// its moov box and whose sidx lists fragments that each start with a moof box, from time 0 upwards.
func TestParseMP4(t *testing.T) {
	t.Parallel()

	data := fixture(t, "dash.m4a")

	index, ok := parseMP4(data[:headBytes])
	require.True(t, ok)

	// The ftyp box takes the first 32 bytes, and the moov box follows it.
	assert.Equal(t, "moov", string(data[36:40]))
	assert.Equal(t, 32+int(binary.BigEndian.Uint32(data[32:])), index.header)
	require.Greater(t, len(index.frags), 5)
	assert.Equal(t, time.Duration(0), index.frags[0].At)

	for i, frag := range index.frags {
		assert.Equal(t, "moof", string(data[frag.Pos+4:frag.Pos+8]), "fragment %d starts with moof", i)

		if i > 0 {
			assert.Greater(t, frag.At, index.frags[i-1].At)
		}
	}
}

// TestParseMP4Refuses covers MP4 bytes without a sidx box, and bytes that are no MP4 file.
func TestParseMP4Refuses(t *testing.T) {
	t.Parallel()

	moov := mp4test.Box("moov", make([]byte, 16))
	_, ok := parseMP4(append(mp4test.Box("ftyp", []byte("isom")), append(moov, mp4test.Box("mdat", nil)...)...))
	assert.False(t, ok)

	_, ok = parseMP4(fixture(t, "dash.webm")[:4096])
	assert.False(t, ok)
}

// TestParseMP4Boxes covers a sidx box with each size of header after other boxes, and box sizes that do not
// fit. The search ends at such a size.
func TestParseMP4Boxes(t *testing.T) {
	t.Parallel()

	// The box has version 0, reference 1, and 1,000 ticks a second. Its one fragment starts at once.
	body := []byte("\x00\x00\x00\x00\x00\x00\x00\x01\x00\x00\x03\xe8\x00\x00\x00\x00\x00\x00\x00\x00\x00\x00\x00\x01" +
		"\x00\x00\x00\x64\x00\x00\x07\xd0\x90\x00\x00\x00")
	front := slices.Concat(mp4test.Box("ftyp", []byte("isom")), mp4test.Box("moov", make([]byte, 16)))
	narrow, large := mp4test.Box("sidx", body), mp4test.LargeBox("sidx", body)

	for name, tt := range map[string]struct {
		rest []byte
		want []cuePoint
		ok   bool
	}{
		"32-bit size":            {rest: narrow, want: []cuePoint{{At: 0, Pos: int64(len(front) + len(narrow))}}, ok: true},
		"64-bit size":            {rest: large, want: []cuePoint{{At: 0, Pos: int64(len(front) + len(large))}}, ok: true},
		"size inside the header": {rest: append([]byte("\x00\x00\x00\x04free"), narrow...), want: nil, ok: false},
		"size near the largest": {
			rest: append([]byte("\x00\x00\x00\x01free\x7f\xff\xff\xff\xff\xff\xff\xff"), narrow...), want: nil, ok: false,
		},
		"size above the largest": {
			rest: append([]byte("\x00\x00\x00\x01free\xff\xff\xff\xff\xff\xff\xff\xff"), narrow...), want: nil, ok: false,
		},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()

			index, ok := parseMP4(slices.Concat(front, tt.rest))
			assert.Equal(t, tt.ok, ok)
			assert.Equal(t, tt.want, index.frags)
			assert.Equal(t, len(front), index.header)
		})
	}
}

// TestReadSidx covers a version 1 sidx with 64-bit times, and one whose reference points at another
// sidx, which gofi does not follow.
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
		{At: 500 * time.Millisecond, Pos: 1010},
		{At: 2500 * time.Millisecond, Pos: 1110},
	}, readSidx(body, 1000))

	binary.BigEndian.PutUint32(body[32:], refTypeBit|100)
	assert.Nil(t, readSidx(body, 1000))
	assert.Nil(t, readSidx(body[:20], 1000))
}

// TestReadSidxOverflow covers a version 1 sidx whose times run past the longest a [time.Duration]
// holds, about 292 years.
//
// At one tick a second, the first fragment starts at the last whole second a Duration holds and
// lasts 2 seconds, which starts the second fragment past the longest Duration. The fragments stop
// at the first whose time does not fit, and a start past it lists none.
func TestReadSidxOverflow(t *testing.T) {
	t.Parallel()

	last := uint64(math.MaxInt64 / int64(time.Second))

	sidx := func(start uint64) []byte {
		body := []byte{1, 0, 0, 0}
		body = binary.BigEndian.AppendUint32(body, 1)
		body = binary.BigEndian.AppendUint32(body, 1)
		body = binary.BigEndian.AppendUint64(body, start)
		body = binary.BigEndian.AppendUint64(body, 0)
		body = append(body, 0, 0, 0, 2)

		for range 2 {
			body = binary.BigEndian.AppendUint32(body, 100)
			body = binary.BigEndian.AppendUint32(body, 2)
			body = binary.BigEndian.AppendUint32(body, 0x90000000)
		}

		return body
	}

	assert.Equal(t, []cuePoint{{At: time.Duration(last) * time.Second, Pos: 1000}}, readSidx(sidx(last), 1000))
	assert.Empty(t, readSidx(sidx(1<<62), 1000))
}
