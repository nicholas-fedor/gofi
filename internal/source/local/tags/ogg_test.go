// Copyright (c) Nicholas Fedor 2027 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package tags

import (
	"bytes"
	"encoding/base64"
	"slices"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/internal/audio/flactest"
	"github.com/nicholas-fedor/gofi/internal/audio/header"

	"github.com/nicholas-fedor/flac-decoder/metadata"
)

// The layout of an Ogg page, after RFC 3533.
const (
	// oggPageHead is the size of a page's header before its segment table.
	oggPageHead = 27
	// oggFlagsAt is the offset of the page's flags.
	oggFlagsAt = 5
	// oggContinued flags a page that starts with the rest of the packet before it.
	oggContinued = 0x01
	// oggSerialAt is the offset of the number of the page's stream.
	oggSerialAt = 14
	// oggSegmentsAt is the offset of the page's segment count.
	oggSegmentsAt = 26
	// maxLacing is the size of a segment that a packet continues past.
	maxLacing = 255
)

// oggIdent is the identification header at the start of the test streams.
const oggIdent = "\x01vorbis-ident"

// oggPageOf returns an Ogg page without a checksum.
//
// Parameters:
//   - serial: the number of the page's stream, below 256.
//   - flags: the page's flags.
//   - table: the lacing values.
//   - body: the segments.
//
// Returns:
//   - []byte: the page.
func oggPageOf(serial, flags byte, table, body []byte) []byte {
	head := make([]byte, oggPageHead, oggPageHead+len(table)+len(body))
	copy(head, header.OggMagic)
	head[oggFlagsAt] = flags
	head[oggSerialAt] = serial
	head[oggSegmentsAt] = byte(len(table))

	return append(append(head, table...), body...)
}

// oggOf returns an Ogg stream whose first packet is an identification header and whose second,
// the comment header, is split across pages of at most perPage segments.
//
// Parameters:
//   - comments: the comment header.
//   - perPage: the most segments one page holds.
//
// Returns:
//   - []byte: the stream.
func oggOf(comments []byte, perPage int) []byte {
	var lacing []byte

	for left := len(comments); ; left -= maxLacing {
		if left < maxLacing {
			lacing = append(lacing, byte(left))

			break
		}

		lacing = append(lacing, maxLacing)
	}

	stream := oggPageOf(0, 0, []byte{byte(len(oggIdent))}, []byte(oggIdent))
	flags := byte(0)

	for at := 0; len(lacing) > 0; {
		count := min(perPage, len(lacing))
		size := 0

		for _, value := range lacing[:count] {
			size += int(value)
		}

		stream = append(stream, oggPageOf(0, flags, lacing[:count], comments[at:at+size])...)
		lacing, at, flags = lacing[count:], at+size, oggContinued
	}

	return stream
}

// TestOgg covers the comment header of an Ogg file, wherever it lies:
//   - across pages, and around a page of another stream.
//   - in the first packet, and after other packets or an unfinished one.
//   - in a Vorbis stream and an Opus stream.
//
// It also covers damaged files. A picture that declares more bytes than its comment has does not count.
func TestOgg(t *testing.T) {
	t.Parallel()

	good := pictureBlockOf(metadata.PictureFrontCover, "image/png", 4, []byte("\x89PNG"))
	huge := pictureBlockOf(metadata.PictureFrontCover, "image/png", 1<<32-1, []byte("\x89PNG"))
	list := func(block []byte) []byte {
		return flactest.VorbisComment("TITLE=x", "ALBUM="+strings.Repeat("y", maxLacing),
			"METADATA_BLOCK_PICTURE="+base64.StdEncoding.EncodeToString(block)).Body
	}
	vorbis := func(block []byte) []byte { return append([]byte("\x03vorbis"), list(block)...) }

	// firstPage is the size of a stream's first page, which has only its identification header.
	const firstPage = oggPageHead + 1 + len(oggIdent)

	stream := oggOf(vorbis(good), maxLacing)
	other := oggPageOf(1, 0, []byte{4}, []byte("junk"))
	unfinished := oggPageOf(0, 0, []byte{maxLacing}, bytes.Repeat([]byte("x"), maxLacing))
	split := oggOf(vorbis(good), 1)
	secondPage := firstPage + oggPageHead + 1 + maxLacing

	tests := map[string]struct {
		file    []byte
		title   string
		picture bool
	}{
		"one page":                 {file: stream, title: "x", picture: true},
		"pages of one segment":     {file: split, title: "x", picture: true},
		"around another stream":    {file: slices.Concat(split[:secondPage], other, split[secondPage:]), title: "x", picture: true},
		"first packet":             {file: stream[firstPage:], title: "x", picture: true},
		"after another packet":     {file: slices.Concat(other, stream), title: "x", picture: true},
		"after an unfinished one":  {file: slices.Concat(stream[:firstPage], unfinished, stream[firstPage:]), title: "x", picture: true},
		"Opus":                     {file: oggOf(append([]byte("OpusTags"), list(good)...), 2), title: "x", picture: true},
		"huge picture":             {file: oggOf(vorbis(huge), 1), title: "x"},
		"picture not base64":       {file: oggOf(append([]byte("\x03vorbis"), flactest.VorbisComment("TITLE=x", "METADATA_BLOCK_PICTURE=!!").Body...), 1), title: "x"},
		"comments cut":             {file: oggOf(vorbis(good)[:20], 1)},
		"page cut":                 {file: stream[:len(stream)-1]},
		"no comments":              {file: stream[:firstPage]},
		"something other than Ogg": {file: append(slices.Clone(stream[:firstPage]), "not a page, and long enough for a header"...)},
	}

	for name, tt := range tests {
		t.Run(name, func(t *testing.T) {
			t.Parallel()

			found, err := Read(t.Context(), bytes.NewReader(tt.file))
			require.NoError(t, err)
			assert.Equal(t, tt.title, found.Title)

			cover, err := Cover(t.Context(), bytes.NewReader(tt.file))
			require.NoError(t, err)

			if !tt.picture {
				assert.Equal(t, Picture{}, cover)

				return
			}

			assert.Equal(t, Picture{MediaType: "image/png", Data: []byte("\x89PNG")}, cover)
		})
	}
}

// TestOggWithoutComments covers an Ogg file without comments in its first 32 MiB, which is read no
// further.
func TestOggWithoutComments(t *testing.T) {
	t.Parallel()

	page := oggPageOf(0, 0, bytes.Repeat([]byte{maxLacing - 1}, maxLacing), make([]byte, maxLacing*(maxLacing-1)))
	file := bytes.NewReader(bytes.Repeat(page, maxCommentPacket/len(page)+10))

	assert.Empty(t, oggComments(&watchedFile{ReadSeeker: file, ctx: t.Context(), err: nil}).Fields)
	assert.Positive(t, file.Len())
}
