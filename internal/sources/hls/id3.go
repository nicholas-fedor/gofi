// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package hls

import (
	"bytes"
	"encoding/binary"
	"strings"
	"unicode/utf16"
)

// The ID3v2 tags at the start of packed audio segments.
const (
	// id3Magic starts an ID3v2 tag.
	id3Magic = "ID3"
	// id3HeaderSize is the size of the tag header, and of the footer a tag may have.
	id3HeaderSize = 10
	// frameHeaderSize is the size of a frame header in ID3v2.3 and ID3v2.4.
	frameHeaderSize = 10
	// flagExtended marks a tag with an extended header.
	flagExtended = 0x40
	// flagFooter marks an ID3v2.4 tag with a footer.
	flagFooter = 0x10
	// version3 is ID3v2.3, whose sizes are plain integers.
	version3 = 3
	// version4 is ID3v2.4, whose sizes are syncsafe.
	version4 = 4
	// syncsafeBits is how many bits each byte of a syncsafe integer holds.
	syncsafeBits = 7
	// syncsafeMask keeps the bits of one byte of a syncsafe integer.
	syncsafeMask = 0x7f
	// titleFrame names the title frame.
	titleFrame = "TIT2"
	// artistFrame names the artist frame.
	artistFrame = "TPE1"
	// titleSeparator joins an artist and a title, as stations' titles do.
	titleSeparator = " - "
	// intSize is the size of a frame ID and of the sizes in a tag.
	intSize = 4
	// unitSize is the size of a UTF-16 code unit and of its byte order mark.
	unitSize = 2
	// minText is the size of the shortest text frame that holds text: its encoding byte and one
	// byte.
	minText = 2
)

// Text encodings of ID3v2 text frames.
const (
	// encodingLatin1 is ISO-8859-1.
	encodingLatin1 = iota
	// encodingUTF16 is UTF-16 with a byte order mark.
	encodingUTF16
	// encodingUTF16BE is UTF-16 big-endian without one.
	encodingUTF16BE
	// encodingUTF8 is UTF-8.
	encodingUTF8
)

// id3Size returns the size of the ID3v2 tag that head starts with.
//
// Parameters:
//   - head: at least the first [id3HeaderSize] bytes of a segment.
//
// Returns:
//   - int: the size of the whole tag, header and footer included, or 0 when head does not start
//     with a tag.
func id3Size(head []byte) int {
	if len(head) < id3HeaderSize || string(head[:len(id3Magic)]) != id3Magic {
		return 0
	}

	size := id3HeaderSize + syncsafe(head[6:10])
	if head[5]&flagFooter != 0 {
		size += id3HeaderSize
	}

	return size
}

// id3Title returns the title an ID3v2.3 or ID3v2.4 tag gives: Artist - Title when it names
// both, or the title alone.
//
// Parameters:
//   - tag: the whole tag, from its header.
//
// Returns:
//   - string: the title, or "" when the tag gives none or is of another version.
func id3Title(tag []byte) string {
	if id3Size(tag) == 0 {
		return ""
	}

	version, flags := tag[3], tag[5]
	if version != version3 && version != version4 {
		return ""
	}

	frames := tag[id3HeaderSize:min(len(tag), id3HeaderSize+syncsafe(tag[6:10]))]

	if flags&flagExtended != 0 {
		frames = skipExtended(frames, version)
	}

	title, artist := textFrames(frames, version)

	switch {
	case title == "":
		return ""
	case artist == "":
		return title
	default:
		return artist + titleSeparator + title
	}
}

// skipExtended returns the frames after a tag's extended header.
//
// Parameters:
//   - frames: the tag's body, from its extended header.
//   - version: the tag's major version.
//
// Returns:
//   - []byte: the frames, or none when the extended header does not fit.
func skipExtended(frames []byte, version byte) []byte {
	if len(frames) < intSize {
		return nil
	}

	// ID3v2.4 counts the extended header's own size in it, and ID3v2.3 leaves it out.
	size := syncsafe(frames[:intSize])
	if version == version3 {
		size = int(binary.BigEndian.Uint32(frames[:intSize])) + intSize
	}

	if size < 0 || size > len(frames) {
		return nil
	}

	return frames[size:]
}

// textFrames finds the title and artist frames among a tag's frames.
//
// Parameters:
//   - frames: the frames.
//   - version: the tag's major version.
//
// Returns:
//   - string: the title, or "".
//   - string: the artist, or "".
//
//nolint:nonamedreturns // Same-type returns need names.
func textFrames(frames []byte, version byte) (title, artist string) {
	for len(frames) >= frameHeaderSize && frames[0] != 0 {
		id := string(frames[:intSize])

		size := syncsafe(frames[4:8])
		if version == version3 {
			size = int(binary.BigEndian.Uint32(frames[4:8]))
		}

		body := frames[frameHeaderSize:]
		if size < 0 || size > len(body) {
			break
		}

		switch id {
		case titleFrame:
			title = decodeText(body[:size])
		case artistFrame:
			artist = decodeText(body[:size])
		default:
		}

		frames = body[size:]
	}

	return title, artist
}

// decodeText decodes the first value of a text frame.
//
// Parameters:
//   - body: the frame's body: an encoding byte, then the text.
//
// Returns:
//   - string: the text, or "" for an empty frame or an unknown encoding.
func decodeText(body []byte) string {
	if len(body) < minText {
		return ""
	}

	text := body[1:]

	switch body[0] {
	case encodingLatin1:
		value, _, _ := bytes.Cut(text, []byte{0})

		return latin1(value)
	case encodingUTF8:
		value, _, _ := bytes.Cut(text, []byte{0})

		return strings.ToValidUTF8(string(value), "")
	case encodingUTF16:
		if len(text) >= unitSize && text[0] == 0xff && text[1] == 0xfe {
			return utf16Text(text[unitSize:], binary.LittleEndian)
		}

		return utf16Text(bytes.TrimPrefix(text, []byte{0xfe, 0xff}), binary.BigEndian)
	case encodingUTF16BE:
		return utf16Text(text, binary.BigEndian)
	default:
		return ""
	}
}

// latin1 decodes ISO-8859-1 text.
//
// Parameters:
//   - text: the bytes.
//
// Returns:
//   - string: the text.
func latin1(text []byte) string {
	runes := make([]rune, 0, len(text))
	for _, b := range text {
		runes = append(runes, rune(b))
	}

	return string(runes)
}

// utf16Text decodes UTF-16 text up to its first NUL.
//
// Parameters:
//   - text: the bytes, without a byte order mark.
//   - order: the byte order.
//
// Returns:
//   - string: the text.
func utf16Text(text []byte, order binary.ByteOrder) string {
	units := make([]uint16, 0, len(text)/unitSize)

	for ; len(text) >= unitSize; text = text[unitSize:] {
		unit := order.Uint16(text[:unitSize])
		if unit == 0 {
			break
		}

		units = append(units, unit)
	}

	return string(utf16.Decode(units))
}

// syncsafe decodes a 4-byte syncsafe integer, whose bytes hold 7 bits each.
//
// Parameters:
//   - b: the 4 bytes.
//
// Returns:
//   - int: the value.
func syncsafe(b []byte) int {
	value := 0
	for _, part := range b[:intSize] {
		value = value<<syncsafeBits | int(part&syncsafeMask)
	}

	return value
}
