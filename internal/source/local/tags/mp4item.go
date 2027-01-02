// Copyright (c) Nicholas Fedor 2027 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package tags

import (
	"encoding/binary"
	"iter"
	"strconv"
	"strings"

	"github.com/nicholas-fedor/gofi/internal/audio/id3"
	"github.com/nicholas-fedor/gofi/internal/audio/mp4"
)

// decoder decodes a value of an item, by its type and its bytes. It gives false for one it cannot decode.
type decoder func(kind uint32, data []byte) (string, bool)

// itemField is what an item says of its track.
type itemField struct {
	// decode decodes the item's values.
	decode decoder
	// name is the name of the field.
	name string
}

// The MP4 items that do not give a field.
const (
	// coverItem has the pictures.
	coverItem = "covr"
	// freeformItem has a text whose name is not a box type, such as a loudness tag.
	freeformItem = "----"
)

// The boxes inside an item.
const (
	// dataBox is one value of an item.
	dataBox = "data"
	// meanBox holds the domain of a freeform item's name.
	meanBox = "mean"
	// nameBox holds a freeform item's name.
	nameBox = "name"
	// itunesMean is the domain of the names that taggers agree on.
	itunesMean = "com.apple.iTunes"
	// versionSize is the size of the version and flags that a box can start with.
	versionSize = 4
	// dataHeaderSize is the size of a value's type and locale, which come before the value.
	dataHeaderSize = 8
)

// The types of an item's values.
const (
	// typeImplicit is a value whose type follows from its item.
	typeImplicit = 0
	// typeUTF8 is a text.
	typeUTF8 = 1
	// typeJPEG is a JPEG picture.
	typeJPEG = 13
	// typePNG is a PNG picture.
	typePNG = 14
	// typeSigned is a signed number.
	typeSigned = 21
	// typeUnsigned is an unsigned number.
	typeUnsigned = 22
	// typeBMP is a BMP picture.
	typeBMP = 27
	// typeMask keeps the type of a value, without the byte that says how types are numbered.
	typeMask = 0xFFFFFF
)

// The layout of a number item's value.
const (
	// numberAt is the offset of the number.
	numberAt = 2
	// numberSize is the size of a number.
	numberSize = 2
)

// itemFields gives the field of each item, and how its values read.
var itemFields = map[string]itemField{
	"\xa9nam": {name: fieldTitle, decode: textValue}, "\xa9ART": {name: fieldArtist, decode: textValue},
	"\xa9art": {name: fieldArtist, decode: textValue}, "\xa9alb": {name: fieldAlbum, decode: textValue},
	"aART": {name: fieldAlbumArtist, decode: textValue}, "\xa9gen": {name: fieldGenre, decode: textValue},
	"gnre": {name: fieldGenre, decode: genreValue}, "\xa9lyr": {name: fieldLyrics, decode: textValue},
	"\xa9day": {name: fieldDate, decode: textValue}, "trkn": {name: fieldTrack, decode: numberValue},
	"disk": {name: fieldDisc, decode: numberValue}, "sonm": {name: fieldTitleSort, decode: textValue},
	"soar": {name: fieldArtistSort, decode: textValue}, "soal": {name: fieldAlbumSort, decode: textValue},
	"soaa": {name: fieldAlbumArtistSort, decode: textValue},
}

// children yields the boxes in the body of an item, up to the first malformed one.
//
// Parameters:
//   - body: the item's body.
//
// Returns:
//   - [iter.Seq2][string, []byte]: the type and the body of each box.
func children(body []byte) iter.Seq2[string, []byte] {
	return func(yield func(string, []byte) bool) {
		size := int64(len(body))

		for pos := int64(0); pos < size; {
			found, ok := mp4.ParseBox(body[pos:], pos, size)
			if !ok || !yield(found.Type, body[found.Start:found.End]) {
				return
			}

			pos = found.End
		}
	}
}

// values yields the values of an item.
//
// Parameters:
//   - body: the item's body.
//
// Returns:
//   - [iter.Seq2][uint32, []byte]: the type and the bytes of each value.
func values(body []byte) iter.Seq2[uint32, []byte] {
	return func(yield func(uint32, []byte) bool) {
		for kind, data := range children(body) {
			if kind != dataBox || len(data) < dataHeaderSize {
				continue
			}

			if !yield(binary.BigEndian.Uint32(data)&typeMask, data[dataHeaderSize:]) {
				return
			}
		}
	}
}

// firstValue returns the first value of an item that decodes.
//
// Parameters:
//   - body: the item's body.
//   - decode: decodes a value.
//
// Returns:
//   - string: the text, or "" when no value decodes.
func firstValue(body []byte, decode decoder) string {
	for kind, data := range values(body) {
		text, ok := decode(kind, data)
		if ok {
			return text
		}
	}

	return ""
}

// textValue decodes a text.
//
// Parameters:
//   - kind: the value's type.
//   - data: the value.
//
// Returns:
//   - string: the text, without malformed UTF-8.
//   - bool: false for a value of another type.
func textValue(kind uint32, data []byte) (string, bool) {
	return strings.ToValidUTF8(string(data), ""), kind == typeImplicit || kind == typeUTF8
}

// numberValue decodes the number of a track or a disc, which a count follows.
//
// Parameters:
//   - kind: the value's type.
//   - data: the value.
//
// Returns:
//   - string: the number.
//   - bool: false for a value of another type or one cut short.
func numberValue(kind uint32, data []byte) (string, bool) {
	if !isNumber(kind) || len(data) < numberAt+numberSize {
		return "", false
	}

	return strconv.Itoa(int(binary.BigEndian.Uint16(data[numberAt:]))), true
}

// genreValue decodes the number of an ID3v1 genre, counted from 1.
//
// Parameters:
//   - kind: the value's type.
//   - data: the value.
//
// Returns:
//   - string: the genre's name, or "" for a number without a genre.
//   - bool: false for a value of another type or one cut short.
func genreValue(kind uint32, data []byte) (string, bool) {
	if !isNumber(kind) || len(data) < numberSize {
		return "", false
	}

	return id3.GenreName(int(binary.BigEndian.Uint16(data)) - 1), true
}

// isNumber reports whether a type is that of a number.
//
// Parameters:
//   - kind: the type.
//
// Returns:
//   - bool: whether it is. A value without a type counts.
func isNumber(kind uint32) bool {
	return kind == typeImplicit || kind == typeSigned || kind == typeUnsigned
}

// freeform returns the name and the text of a freeform item.
//
// Parameters:
//   - body: the item's body.
//
// Returns:
//   - name: the name, or "" for an item whose name iTunes did not define.
//   - text: the first value.
//
//nolint:nonamedreturns // Same-type returns need names.
func freeform(body []byte) (name, text string) {
	var mean string

	for kind, data := range children(body) {
		if len(data) < versionSize {
			continue
		}

		switch kind {
		case meanBox:
			mean = string(data[versionSize:])
		case nameBox:
			name = string(data[versionSize:])
		default:
		}
	}

	if mean != itunesMean {
		return "", ""
	}

	return name, firstValue(body, textValue)
}

// pictureType returns the media type of a cover item's value.
//
// Parameters:
//   - kind: the value's type.
//
// Returns:
//   - string: the media type, or "" for a value of another type.
func pictureType(kind uint32) string {
	switch kind {
	case typeJPEG:
		return "image/jpeg"
	case typePNG:
		return "image/png"
	case typeBMP:
		return "image/bmp"
	default:
		return ""
	}
}
