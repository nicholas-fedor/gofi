// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package hls

import (
	"encoding/binary"
	"testing"

	"github.com/stretchr/testify/assert"
)

// TestID3Title covers the titles of the ID3 tags packed audio segments start with:
//   - the artist and the title joined.
//   - the title alone.
//   - a tag without either.
//   - ID3v2.3's plain sizes.
//   - the four text encodings.
//   - an extended header.
//   - tags gofi does not read.
func TestID3Title(t *testing.T) {
	t.Parallel()

	utf16le := []byte{0xff, 0xfe, 'K', 0, 'e', 0, 'r', 0, 'a', 0, 'l', 0, 'a', 0, 0, 0}
	utf16be := []byte{0, 'K', 0, 'e', 0, 'r', 0, 'a', 0, 'l', 0, 'a'}
	priv := append([]byte("PRIV"), 0, 0, 0, 4, 0, 0, 'a', 'b', 'c', 'd')

	tests := []struct {
		// name names the case.
		name string
		// tag is the tag.
		tag []byte
		// want is the title.
		want string
	}{
		{name: "artist and title", tag: id3v24(textFrame("TPE1", "Bonobo"), textFrame("TIT2", "Kerala")), want: "Bonobo - Kerala"},
		{name: "title alone", tag: id3v24(priv, textFrame("TIT2", "Kerala")), want: "Kerala"},
		{name: "artist alone", tag: id3v24(textFrame("TPE1", "Bonobo")), want: ""},
		{name: "no frames", tag: id3v24(), want: ""},
		{name: "v2.3 latin1", tag: id3Tag(3, 0, textFrameV23("TIT2", encodingLatin1, []byte("Caf\xe9\x00"))), want: "Café"},
		{name: "v2.3 utf16 bom", tag: id3Tag(3, 0, textFrameV23("TIT2", encodingUTF16, utf16le)), want: "Kerala"},
		{name: "v2.3 utf16be", tag: id3Tag(3, 0, textFrameV23("TIT2", encodingUTF16BE, utf16be)), want: "Kerala"},
		{name: "unknown encoding", tag: id3Tag(3, 0, textFrameV23("TIT2", 9, []byte("x"))), want: ""},
		{
			name: "v2.4 extended header", tag: id3Tag(4, flagExtended, append([]byte{0, 0, 0, 6, 1, 0},
				textFrame("TIT2", "Kerala")...)), want: "Kerala",
		},
		{
			name: "v2.3 extended header", tag: id3Tag(3, flagExtended, append(binary.BigEndian.AppendUint32(nil, 6),
				append([]byte{0, 0, 0, 0, 0, 0}, textFrameV23("TIT2", encodingUTF8, []byte("Kerala"))...)...)),
			want: "Kerala",
		},
		{name: "v2.2", tag: id3Tag(2, 0, []byte("TT2\x00\x00\x07\x00Kerala")), want: ""},
		{name: "not a tag", tag: []byte("TAG not id3 at all"), want: ""},
		{name: "frame overruns", tag: id3v24(append([]byte("TIT2"), 0, 0, 0x7f, 0x7f, 0, 0, 3, 'x')), want: ""},
		{name: "truncated extended header", tag: id3Tag(4, flagExtended, []byte{0, 0}), want: ""},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			assert.Equal(t, tt.want, id3Title(tt.tag))
		})
	}
}

// TestID3Size covers the size of a tag: its header and body, and a footer when the tag has
// one.
func TestID3Size(t *testing.T) {
	t.Parallel()

	tag := id3v24(textFrame("TIT2", "Kerala"))

	assert.Equal(t, len(tag), id3Size(tag))
	assert.Equal(t, len(tag)+id3HeaderSize, id3Size(id3Tag(4, flagFooter, textFrame("TIT2", "Kerala"))))
	assert.Zero(t, id3Size([]byte("ID3")))
	assert.Zero(t, id3Size(silentFrames(1)))
}

// TestDecodeText covers a frame too short to hold text.
func TestDecodeText(t *testing.T) {
	t.Parallel()

	assert.Empty(t, decodeText([]byte{encodingUTF8}))
	assert.Equal(t, "ok", decodeText([]byte{encodingUTF8, 'o', 'k', 0, 'x'}), "the first value of several")
}
