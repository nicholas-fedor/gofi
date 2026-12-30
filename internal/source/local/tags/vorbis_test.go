// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package tags

import (
	"bytes"
	"encoding/binary"
	"testing"

	"github.com/stretchr/testify/assert"

	"github.com/nicholas-fedor/flac-decoder/metadata"
)

// pictureBlockOf returns a picture block.
//
// Parameters:
//   - kind: what the picture shows.
//   - mediaType: the picture's media type.
//   - declared: the data length the block declares.
//   - data: the picture's bytes.
//
// Returns:
//   - []byte: the block.
func pictureBlockOf(kind metadata.PictureType, mediaType string, declared int, data []byte) []byte {
	var block bytes.Buffer

	field := func(value uint32) { _ = binary.Write(&block, binary.BigEndian, value) }

	field(uint32(kind))
	field(uint32(len(mediaType)))
	block.WriteString(mediaType)
	field(0)

	for range 4 {
		field(1)
	}

	field(uint32(declared))
	block.Write(data)

	return block.Bytes()
}

// TestAddComments covers Vorbis comments as fields. A name counts in any case, and the last of several
// comments with it does.
func TestAddComments(t *testing.T) {
	t.Parallel()

	found := make(fields)

	found.addComments(metadata.VorbisComment{Vendor: "", Fields: []metadata.Field{
		{Name: "ARTIST", Value: "First"}, {Name: "Title", Value: "x"}, {Name: "artist", Value: "Last"},
	}})
	assert.Equal(t, fields{fieldArtist: "Last", fieldTitle: "x"}, found)
}
