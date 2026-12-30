// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package id3

import (
	"bytes"
	"encoding/binary"
	"strings"
	"unicode/utf16"
)

// Text encodings, which the first byte of a frame with text names.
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

const (
	// unitSize is the size of a UTF-16 code unit.
	unitSize = 2
	// languageSize is the size of the language in front of lyrics.
	languageSize = 3
	// nul ends a text.
	nul = "\x00"
	// markBE is the byte order mark of big-endian UTF-16.
	markBE = "\xFE\xFF"
	// markLE is the byte order mark of little-endian UTF-16.
	markLE = "\xFF\xFE"
)

// Text returns the first text of a text frame that is not blank.
//
// Returns:
//   - string: the text, trimmed, or "" for a frame without text or in an unknown encoding.
func (f Frame) Text() string {
	encoding, texts := f.encoded()

	return firstText(encoding, texts)
}

// UserText returns the name and the text of a TXXX frame.
//
// Returns:
//   - name: the name, such as "replaygain_track_gain".
//   - text: the text, trimmed, or "" for a frame without any.
//
//nolint:nonamedreturns // Same-type returns need names.
func (f Frame) UserText() (name, text string) {
	encoding, rest := f.encoded()
	described, texts := cutText(encoding, rest)

	return decodeText(encoding, described), firstText(orderOf(encoding, described), texts)
}

// Lyrics returns the text of a USLT frame, which can have many lines.
//
// Returns:
//   - string: the lyrics, or "" for a frame without any.
func (f Frame) Lyrics() string {
	encoding, rest := f.encoded()
	if len(rest) < languageSize {
		return ""
	}

	described, lyrics := cutText(encoding, rest[languageSize:])

	return strings.TrimRight(decodeText(orderOf(encoding, described), lyrics), nul)
}

// encoded splits a frame with text into its encoding and the rest.
//
// Returns:
//   - byte: the encoding.
//   - []byte: what follows it, or nil for an empty frame.
func (f Frame) encoded() (byte, []byte) {
	if len(f.body) == 0 {
		return encodingLatin1, nil
	}

	return f.body[0], f.body[1:]
}

// firstText decodes the first of several texts that is not blank.
//
// Parameters:
//   - encoding: the texts' encoding.
//   - texts: the texts, with a NUL between them.
//
// Returns:
//   - string: the text, trimmed, or "" when each one is blank.
func firstText(encoding byte, texts []byte) string {
	for len(texts) > 0 {
		var stored []byte

		stored, texts = cutText(encoding, texts)

		text := strings.TrimSpace(decodeText(encoding, stored))
		if text != "" {
			return text
		}

		encoding = orderOf(encoding, stored)
	}

	return ""
}

// cutText cuts data at the first NUL of an encoding.
//
// Parameters:
//   - encoding: the encoding.
//   - data: the bytes.
//
// Returns:
//   - before: the bytes before the NUL, or the whole of data without one.
//   - after: the bytes after it, or nil without one.
//
//nolint:nonamedreturns // Same-type returns need names.
func cutText(encoding byte, data []byte) (before, after []byte) {
	if encoding != encodingUTF16 && encoding != encodingUTF16BE {
		before, after, _ = bytes.Cut(data, []byte(nul))

		return before, after
	}

	for at := 0; at+unitSize <= len(data); at += unitSize {
		if data[at] == 0 && data[at+1] == 0 {
			return data[:at], data[at+unitSize:]
		}
	}

	return data, nil
}

// orderOf returns the encoding that holds from a text on. A byte order mark sets the byte order of the texts after
// it too, since some programs mark only the first text of a frame.
//
// Parameters:
//   - encoding: the encoding before the text.
//   - data: the text.
//
// Returns:
//   - byte: the encoding. Without a byte order mark, it stays the same.
func orderOf(encoding byte, data []byte) byte {
	switch {
	case encoding != encodingUTF16 && encoding != encodingUTF16BE:
		return encoding
	case bytes.HasPrefix(data, []byte(markBE)):
		return encodingUTF16BE
	case bytes.HasPrefix(data, []byte(markLE)):
		return encodingUTF16
	default:
		return encoding
	}
}

// decodeText decodes a text.
//
// Parameters:
//   - encoding: the encoding.
//   - data: the bytes. A byte order mark in UTF-16 counts over the encoding's byte order. Without one,
//     UTF-16 that should have a mark is little-endian, which the programs that leave it out write.
//
// Returns:
//   - string: the text without what is malformed, or "" for an unknown encoding.
func decodeText(encoding byte, data []byte) string {
	switch orderOf(encoding, data) {
	case encodingLatin1:
		return latin1(data)
	case encodingUTF8:
		return strings.ToValidUTF8(string(data), "")
	case encodingUTF16BE:
		return utf16Text(bytes.TrimPrefix(data, []byte(markBE)), binary.BigEndian)
	case encodingUTF16:
		return utf16Text(bytes.TrimPrefix(data, []byte(markLE)), binary.LittleEndian)
	default:
		return ""
	}
}

// latin1 decodes ISO-8859-1 text.
//
// Parameters:
//   - data: the bytes.
//
// Returns:
//   - string: the text.
func latin1(data []byte) string {
	var text strings.Builder

	text.Grow(len(data))

	for _, char := range data {
		text.WriteRune(rune(char))
	}

	return text.String()
}

// utf16Text decodes UTF-16 text.
//
// Parameters:
//   - data: the bytes, without a byte order mark. The half of a code unit at the end is left out.
//   - order: the byte order.
//
// Returns:
//   - string: the text.
func utf16Text(data []byte, order binary.ByteOrder) string {
	units := make([]uint16, 0, len(data)/unitSize)

	for ; len(data) >= unitSize; data = data[unitSize:] {
		units = append(units, order.Uint16(data))
	}

	return string(utf16.Decode(units))
}
