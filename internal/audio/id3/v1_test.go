// Copyright (c) Nicholas Fedor 2027 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package id3

import (
	"strconv"
	"testing"

	"github.com/stretchr/testify/assert"
)

// v1Of returns an ID3v1 tag.
//
// Parameters:
//   - title: the title, of at most 30 bytes.
//   - comment: the comment, of at most 30 bytes, which can end with a track.
//   - genre: the genre's number.
//
// Returns:
//   - []byte: the tag.
func v1Of(title, comment string, genre byte) []byte {
	tag := make([]byte, V1Size)
	copy(tag, v1Magic)
	copy(tag[v1TitleAt:], title)
	copy(tag[v1ArtistAt:], "Bj\xf6rk   ")
	copy(tag[v1AlbumAt:], "Homogenic\x00junk")
	copy(tag[v1YearAt:], "1997")
	copy(tag[v1CommentAt:], comment)
	tag[v1GenreAt] = genre

	return tag
}

// TestParseV1 covers an ID3v1 tag, whose comment can give up its last two bytes for the track, and bytes that
// are not a tag.
func TestParseV1(t *testing.T) {
	t.Parallel()

	const long = "012345678901234567890123456789"

	tests := map[string]struct {
		end  []byte
		want V1
		ok   bool
	}{
		"with a track": {
			end:  v1Of("J\xf3ga", long[:28]+"\x00\x02", 52),
			want: V1{Title: "J\u00f3ga", Artist: "Björk", Album: "Homogenic", Year: "1997", Genre: "Electronic", Track: 2},
			ok:   true,
		},
		"without a track": {
			end:  v1Of(long, long, 255),
			want: V1{Title: long, Artist: "Björk", Album: "Homogenic", Year: "1997", Genre: "", Track: 0},
			ok:   true,
		},
		"title cut inside a character": {
			end:  v1Of("\u00e9"+long[:27]+"\xc3", "", 255),
			want: V1{Title: "\u00e9" + long[:27], Artist: "Björk", Album: "Homogenic", Year: "1997", Genre: "", Track: 0},
			ok:   true,
		},
		"empty":   {end: nil, want: V1{}, ok: false},
		"zeros":   {end: make([]byte, V1Size), want: V1{}, ok: false},
		"too few": {end: v1Of("x", "", 0)[1:], want: V1{}, ok: false},
	}

	for name, tt := range tests {
		t.Run(name, func(t *testing.T) {
			t.Parallel()

			found, ok := ParseV1(tt.end)
			assert.Equal(t, tt.ok, ok)
			assert.Equal(t, tt.want, found)
		})
	}
}

// TestV1Text covers the two encodings of an ID3v1 text. UTF-8 can end inside a character only in a text that
// fills its field.
func TestV1Text(t *testing.T) {
	t.Parallel()

	for field, want := range map[string]string{
		"":                          "",
		"Bj\xc3\xb6rk":              "Björk",
		"Bj\xc3\xb6rk\x00junk\xff":  "Björk",
		"Bj\xf6rk":                  "Björk",
		"Caf\xe9":                   "Café",
		"Bj\xc3\xb6rk \xe2\x82":     "Björk ",
		"\xc3\x89t\xe9\x00\x00\x00": "Ã\u0089té",
		"Bj\xc3\xb6rk \xff":         "Bj\u00c3\u00b6rk \u00ff",
		"\xe9t\xe9 \xc3\xa9":        "été Ã©",
	} {
		t.Run(strconv.Quote(field), func(t *testing.T) {
			t.Parallel()

			assert.Equal(t, want, v1Text([]byte(field)))
		})
	}
}
