// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package tags

import (
	"cmp"
	"strconv"
	"strings"
	"unicode"

	"github.com/nicholas-fedor/gofi/internal/catalog"
)

// fields are the tags of a file by the names of the Vorbis comments with the same meaning, in lower
// case.
type fields map[string]string

// The names of the fields other than the loudness ones.
const (
	// fieldTitle is the track's title.
	fieldTitle = "title"
	// fieldArtist is the track's artist.
	fieldArtist = "artist"
	// fieldAlbum is the album's title.
	fieldAlbum = "album"
	// fieldAlbumArtist is the album's artist.
	fieldAlbumArtist = "albumartist"
	// fieldGenre is the track's genre.
	fieldGenre = "genre"
	// fieldLyrics is the track's lyrics.
	fieldLyrics = "lyrics"
	// fieldTrack is the track's number, such as "1" or "1/11".
	fieldTrack = "tracknumber"
	// fieldDisc is the disc's number, such as "1" or "1/2".
	fieldDisc = "discnumber"
	// fieldDate is the date of the release, which starts with the year.
	fieldDate = "date"
	// fieldYear is the year of the release, for a file without a date.
	fieldYear = "year"
	// fieldTitleSort sorts the track's title.
	fieldTitleSort = "titlesort"
	// fieldArtistSort sorts the track's artist.
	fieldArtistSort = "artistsort"
	// fieldAlbumSort sorts the album's title.
	fieldAlbumSort = "albumsort"
	// fieldAlbumArtistSort sorts the album's artist.
	fieldAlbumArtistSort = "albumartistsort"
)

// Limits on what is read of one tag.
const (
	// maxText is the largest text read, far above the longest lyrics.
	maxText = 1 << 20
	// maxCover is the largest picture read, far above the largest cover.
	maxCover = 64 << 20
)

// yearDigits is how many digits of a date give its year.
const yearDigits = 4

// add sets a field, unless the text is "" or the field is set.
//
// Parameters:
//   - name: the field's name.
//   - text: the text.
func (f fields) add(name, text string) {
	if text != "" && f[name] == "" {
		f[name] = text
	}
}

// tags returns what the fields say of a track.
//
// Returns:
//   - Tags: the tags.
func (f fields) tags() Tags {
	return Tags{
		SortNames: catalog.SortNames{
			Title: f.text(fieldTitleSort), Artist: f.text(fieldArtistSort), Album: f.text(fieldAlbumSort),
			AlbumArtist: f.text(fieldAlbumArtistSort),
		},
		Title: f.text(fieldTitle), Artist: f.text(fieldArtist), Album: f.text(fieldAlbum),
		AlbumArtist: f.text(fieldAlbumArtist), Genre: f.text(fieldGenre), Lyrics: f[fieldLyrics], Gain: f.gain(),
		Track: leadingNumber(f.text(fieldTrack)), Disc: leadingNumber(f.text(fieldDisc)),
		Year: year(cmp.Or(f.text(fieldDate), f.text(fieldYear))),
	}
}

// text returns a field without the space and the NUL bytes around it. Some taggers store the end of a C string.
//
// Parameters:
//   - name: the field's name.
//
// Returns:
//   - string: the text, or "" for a field that is not set.
func (f fields) text(name string) string {
	return strings.TrimFunc(f[name], func(char rune) bool { return char == 0 || unicode.IsSpace(char) })
}

// leadingNumber parses the number before an optional "/total", or returns 0.
//
// Parameters:
//   - text: the text.
//
// Returns:
//   - int: the number, or 0.
func leadingNumber(text string) int {
	number, _, _ := strings.Cut(text, "/")

	n, err := strconv.Atoi(strings.TrimSpace(number))
	if err != nil || n < 0 {
		return 0
	}

	return n
}

// year returns the year a date starts with, such as that of "2006-01-02".
//
// Parameters:
//   - date: the date.
//
// Returns:
//   - int: the year, or 0 for a date that does not start with four digits.
func year(date string) int {
	number, err := strconv.ParseUint(date[:min(len(date), yearDigits)], 10, 16)
	if err != nil || len(date) < yearDigits {
		return 0
	}

	return int(number)
}
