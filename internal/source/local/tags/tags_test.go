// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package tags

import (
	"bytes"
	"encoding/base64"
	"encoding/binary"
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// pictureBlockOf returns a picture block of a PNG with data, which declares a data length of
// declared.
//
// Parameters:
//   - declared: the data length the block declares.
//   - data: the picture's bytes.
//
// Returns:
//   - []byte: the block.
func pictureBlockOf(declared uint32, data []byte) []byte {
	var block bytes.Buffer

	field := func(value uint32) { _ = binary.Write(&block, binary.BigEndian, value) }

	field(3)
	field(uint32(len("image/png")))
	block.WriteString("image/png")
	field(0)

	for range pictureFields {
		field(1)
	}

	field(declared)
	block.Write(data)

	return block.Bytes()
}

// commentsOf returns a Vorbis comment list with a vendor and comments.
//
// Parameters:
//   - comments: the comments, each "KEY=value".
//
// Returns:
//   - []byte: the list.
func commentsOf(comments ...string) []byte {
	var list bytes.Buffer

	field := func(value uint32) { _ = binary.Write(&list, binary.LittleEndian, value) }

	field(uint32(len("gofi")))
	list.WriteString("gofi")
	field(uint32(len(comments)))

	for _, comment := range comments {
		field(uint32(len(comment)))
		list.WriteString(comment)
	}

	return list.Bytes()
}

// flacOf returns a FLAC file of metadata blocks, the last of which is flagged as last.
//
// Parameters:
//   - blocks: each block's type and body.
//
// Returns:
//   - []byte: the file.
func flacOf(blocks ...[2][]byte) []byte {
	file := []byte(flacMagic)

	for i, block := range blocks {
		head := block[0][0]
		if i == len(blocks)-1 {
			head |= flacLastBlock
		}

		length := len(block[1])
		file = append(file, head, byte(length>>16), byte(length>>8), byte(length))
		file = append(file, block[1]...)
	}

	return file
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

	page := func(table, body []byte) []byte {
		head := make([]byte, oggPageHead, oggPageHead+len(table)+len(body))
		copy(head, oggMagic)
		head[oggSegmentsAt] = byte(len(table))

		return append(append(head, table...), body...)
	}

	ident := []byte("\x01vorbis-ident")
	stream := page([]byte{byte(len(ident))}, ident)

	for at := 0; len(lacing) > 0; {
		count := min(perPage, len(lacing))
		size := 0

		for _, value := range lacing[:count] {
			size += int(value)
		}

		stream = append(stream, page(lacing[:count], comments[at:at+size])...)
		lacing, at = lacing[count:], at+size
	}

	return stream
}

// TestCheckPictures covers the pictures the tag reader would allocate more memory for than the file
// contains.
//
// They are in a FLAC picture block, a FLAC comment, and an Ogg comment header across pages. It also
// covers the same pictures well formed and files that have no picture the reader reaches.
func TestCheckPictures(t *testing.T) {
	t.Parallel()

	good := pictureBlockOf(4, []byte("\x89PNG"))
	huge := pictureBlockOf(1<<32-1, []byte("\x89PNG"))
	comment := func(block []byte) string { return "METADATA_BLOCK_PICTURE=" + base64.StdEncoding.EncodeToString(block) }
	vorbis := func(block []byte) []byte {
		return append([]byte("\x03vorbis"), commentsOf("TITLE=x", comment(block))...)
	}

	for name, tc := range map[string]struct {
		file []byte
		bad  bool
	}{
		"flac picture":           {file: flacOf([2][]byte{{flacPicture}, good}), bad: false},
		"flac huge picture":      {file: flacOf([2][]byte{{0}, make([]byte, 34)}, [2][]byte{{flacPicture}, huge}), bad: true},
		"flac comment":           {file: flacOf([2][]byte{{flacComments}, commentsOf(comment(good))}), bad: false},
		"flac huge comment":      {file: flacOf([2][]byte{{flacComments}, commentsOf(comment(huge))}), bad: true},
		"flac cut short":         {file: flacOf([2][]byte{{flacPicture}, huge})[:20], bad: false},
		"ogg comment":            {file: oggOf(vorbis(good), 1), bad: false},
		"ogg huge comment":       {file: oggOf(vorbis(huge), 1), bad: true},
		"opus huge comment":      {file: oggOf(append([]byte("OpusTags"), commentsOf(comment(huge))...), 2), bad: true},
		"ogg comment not base64": {file: oggOf(append([]byte("\x03vorbis"), commentsOf("METADATA_BLOCK_PICTURE=!!")...), 1), bad: false},
		"mp3":                    {file: []byte("ID3\x04\x00\x00\x00\x00\x00\x00"), bad: false},
		"empty":                  {file: nil, bad: false},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()

			err := checkPictures(bytes.NewReader(tc.file))
			if tc.bad {
				require.ErrorIs(t, err, errPictureTooLong)
			} else {
				require.NoError(t, err)
			}
		})
	}
}

// TestReadTags covers reading tags through the check. A file with cover art reads whole, from any
// offset. A FLAC file that declares a picture of 4 GiB is refused before the tag reader allocates
// it.
func TestReadTags(t *testing.T) {
	t.Parallel()

	file, err := os.Open(filepath.Join("..", "testdata", "art", "Embedded", "01 Picture.flac"))
	require.NoError(t, err)

	t.Cleanup(func() { _ = file.Close() })

	_, err = file.Seek(100, 0)
	require.NoError(t, err)

	meta, err := Read(file)
	require.NoError(t, err)
	require.NotNil(t, meta.Picture())
	assert.NotEmpty(t, meta.Picture().Data)

	huge := flacOf([2][]byte{{flacPicture}, pictureBlockOf(1<<32-1, []byte("\x89PNG"))})

	_, err = Read(bytes.NewReader(huge))
	require.ErrorIs(t, err, errPictureTooLong)
}
