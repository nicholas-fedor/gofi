// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package id3

import (
	"strconv"
	"testing"

	"github.com/stretchr/testify/assert"
)

// textOf returns a frame of a content.
//
// Parameters:
//   - body: the content.
//
// Returns:
//   - Frame: the frame.
func textOf(body string) Frame {
	return Frame{ID: "TIT2", body: []byte(body), short: false}
}

// TestText covers the text encodings, and which of several texts counts.
func TestText(t *testing.T) {
	t.Parallel()

	for name, tt := range map[string]struct {
		body string
		want string
	}{
		"Latin-1":                       {body: "\x00Caf\xe9", want: "Café"},
		"UTF-8":                         {body: "\x03Café", want: "Café"},
		"UTF-8 malformed":               {body: "\x03Caf\xe9", want: "Caf"},
		"UTF-16 little-endian":          {body: "\x01\xff\xfeH\x00\xe9\x00", want: "Hé"},
		"UTF-16 big-endian":             {body: "\x01\xfe\xff\x00H\x00\xe9", want: "Hé"},
		"UTF-16 without a mark":         {body: "\x01H\x00i\x00", want: "Hi"},
		"UTF-16BE":                      {body: "\x02\x00H\x00i", want: "Hi"},
		"UTF-16 with half a unit":       {body: "\x02\x00H\x00", want: "H"},
		"UTF-16 zero bytes in one unit": {body: "\x02\x4e\x00\x00H", want: "一H"},
		"ended":                         {body: "\x03Hi\x00", want: "Hi"},
		"several":                       {body: "\x03One\x00Two", want: "One"},
		"first is blank":                {body: "\x03 \x00Two", want: "Two"},
		"several in UTF-16":             {body: "\x01\xff\xfe\x00\x00\xff\xfeH\x00", want: "H"},
		"order of the first text":       {body: "\x01\xfe\xff\x00\x00\x00H\x00i", want: "Hi"},
		"order of a later text":         {body: "\x01\xfe\xff\x00\x00\xff\xfeH\x00i\x00", want: "Hi"},
		"trimmed":                       {body: "\x03 Hi ", want: "Hi"},
		"blank":                         {body: "\x03 ", want: ""},
		"encoding alone":                {body: "\x03", want: ""},
		"empty":                         {body: "", want: ""},
		"unknown encoding":              {body: "\x09Hi", want: ""},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()

			assert.Equal(t, tt.want, textOf(tt.body).Text())
		})
	}
}

// TestUserText covers the name and the text of a TXXX frame.
func TestUserText(t *testing.T) {
	t.Parallel()

	for body, want := range map[string][2]string{
		"\x00NAME\x00 text ":                     {"NAME", "text"},
		"\x01\xff\xfeN\x00\x00\x00\xff\xfet\x00": {"N", "t"},
		"\x01\xfe\xff\x00N\x00\x00\x00t":         {"N", "t"},
		"\x00NAME":                               {"NAME", ""},
		"":                                       {"", ""},
	} {
		t.Run(strconv.Quote(body), func(t *testing.T) {
			t.Parallel()

			name, text := textOf(body).UserText()
			assert.Equal(t, want, [2]string{name, text})
		})
	}
}

// TestLyrics covers the text of a USLT frame, which keeps its lines and the space around them.
func TestLyrics(t *testing.T) {
	t.Parallel()

	for body, want := range map[string]string{
		"\x00eng\x00One\nTwo\n":                     "One\nTwo\n",
		"\x03engabout\x00One\x00":                   "One",
		"\x01eng\xff\xfe\x00\x00\xff\xfeO\x00n\x00": "On",
		"\x01eng\xfe\xff\x00\x00\x00O\x00n":         "On",
		"\x00eng":                                   "",
		"\x00en":                                    "",
		"":                                          "",
	} {
		t.Run(strconv.Quote(body), func(t *testing.T) {
			t.Parallel()

			assert.Equal(t, want, textOf(body).Lyrics())
		})
	}
}
