// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package id3

import (
	"bytes"
	"strings"
	"unicode/utf8"
)

// V1 is an ID3v1 tag. A text is "" and the track is 0 when the tag does not give it.
type V1 struct {
	// Title is the track's title, cut to 30 characters.
	Title string
	// Artist is the track's artist, cut to 30 characters.
	Artist string
	// Album is the album's title, cut to 30 characters.
	Album string
	// Year is the year of the release.
	Year string
	// Genre is the name of the track's genre.
	Genre string
	// Track is the track's number on its disc.
	Track int
}

// The layout of an ID3v1 tag.
const (
	// V1Size is the size of an ID3v1 tag, which is the end of its file.
	V1Size = 128
	// v1Magic starts the tag.
	v1Magic = "TAG"
	// v1TitleAt is the offset of the title.
	v1TitleAt = 3
	// v1ArtistAt is the offset of the artist.
	v1ArtistAt = 33
	// v1AlbumAt is the offset of the album.
	v1AlbumAt = 63
	// v1YearAt is the offset of the year.
	v1YearAt = 93
	// v1CommentAt is the offset of the comment.
	v1CommentAt = 97
	// v1TrackAt is the offset of the track. The byte before it is 0 when it is not part of the comment.
	v1TrackAt = 126
	// v1GenreAt is the offset of the genre's number.
	v1GenreAt = 127
)

// ParseV1 parses an ID3v1 tag.
//
// Parameters:
//   - end: the last [V1Size] bytes of a file.
//
// Returns:
//   - V1: the tag.
//   - bool: false when the bytes are not a tag.
func ParseV1(end []byte) (V1, bool) {
	if len(end) != V1Size || !bytes.HasPrefix(end, []byte(v1Magic)) {
		return V1{}, false
	}

	text := func(from, to int) string { return strings.TrimSpace(v1Text(end[from:to])) }

	found := V1{
		Title: text(v1TitleAt, v1ArtistAt), Artist: text(v1ArtistAt, v1AlbumAt), Album: text(v1AlbumAt, v1YearAt),
		Year: text(v1YearAt, v1CommentAt), Genre: GenreName(int(end[v1GenreAt])), Track: 0,
	}

	if end[v1TrackAt-1] == 0 {
		found.Track = int(end[v1TrackAt])
	}

	return found, true
}

// v1Text decodes the text of a field, whose encoding the tag does not name. It counts as UTF-8 when it is
// well-formed, up to a character that the field's end cuts, and else as ISO-8859-1.
//
// Parameters:
//   - field: the whole field, with the NUL bytes after a text that is shorter.
//
// Returns:
//   - string: the text.
func v1Text(field []byte) string {
	data, _, ended := bytes.Cut(field, []byte(nul))
	if utf8.Valid(data) {
		return string(data)
	}

	valid := bytes.ToValidUTF8(data, nil)

	// Only a text that fills its field can be cut. An accented ISO-8859-1 letter at its end looks like a cut
	// character too, and whole characters before it tell them apart.
	fits := !ended && len(data)-len(valid) < utf8.UTFMax
	if fits && bytes.HasPrefix(data, valid) && len(valid) > utf8.RuneCount(valid) {
		return string(valid)
	}

	return latin1(data)
}
