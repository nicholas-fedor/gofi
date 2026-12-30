// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package tags

import (
	"slices"
	"testing"

	"github.com/stretchr/testify/assert"

	"github.com/nicholas-fedor/gofi/internal/audio/mp4/mp4test"
)

// TestFirstValue covers the values of an item. The first one of the right type counts, and one too short or of
// another type gives no text.
func TestFirstValue(t *testing.T) {
	t.Parallel()

	for name, tt := range map[string]struct {
		decode decoder
		want   string
		body   []byte
	}{
		"text":            {decode: textValue, body: valueOf(typeUTF8, "a"), want: "a"},
		"implicit text":   {decode: textValue, body: valueOf(typeImplicit, "a"), want: "a"},
		"several texts":   {decode: textValue, body: slices.Concat(valueOf(typeUTF8, "a"), valueOf(typeUTF8, "b")), want: "a"},
		"after a picture": {decode: textValue, body: slices.Concat(valueOf(typePNG, "a"), valueOf(typeUTF8, "b")), want: "b"},
		"malformed text":  {decode: textValue, body: valueOf(typeUTF8, "a\xff"), want: "a"},
		"cut value":       {decode: textValue, body: valueOf(typeUTF8, "a")[:16], want: ""},
		"short value":     {decode: textValue, body: mp4test.Box(dataBox, []byte("short")), want: ""},
		"other box":       {decode: textValue, body: mp4test.Box("free", make([]byte, 12)), want: ""},
		"track":           {decode: numberValue, body: valueOf(typeImplicit, "\x00\x00\x00\x07"), want: "7"},
		"short track":     {decode: numberValue, body: valueOf(typeImplicit, "\x00\x00\x00"), want: ""},
		"unsigned track":  {decode: numberValue, body: valueOf(typeUnsigned, "\x00\x00\x00\x07"), want: "7"},
		"text track":      {decode: numberValue, body: slices.Concat(valueOf(typeUTF8, "1/11"), valueOf(typeSigned, "\x00\x00\x00\x07")), want: "7"},
		"text genre":      {decode: genreValue, body: slices.Concat(valueOf(typeUTF8, "17"), valueOf(typeImplicit, "\x00\x12")), want: "Rock"},
		"genre":           {decode: genreValue, body: valueOf(typeImplicit, "\x00\x01"), want: "Blues"},
		"no genre":        {decode: genreValue, body: valueOf(typeImplicit, "\x00\x00"), want: ""},
		"short genre":     {decode: genreValue, body: valueOf(typeImplicit, "\x00"), want: ""},
		"empty":           {decode: textValue, body: nil, want: ""},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()

			assert.Equal(t, tt.want, firstValue(tt.body, tt.decode))
		})
	}
}

// TestFreeform covers freeform items, whose name counts only in the domain that iTunes uses.
func TestFreeform(t *testing.T) {
	t.Parallel()

	const headerSize = 8

	for name, tt := range map[string]struct {
		body []byte
		want [2]string
	}{
		"iTunes":       {body: freeformOf(itunesMean, "NAME", "text")[headerSize:], want: [2]string{"NAME", "text"}},
		"other domain": {body: freeformOf("com.example", "NAME", "text")[headerSize:], want: [2]string{}},
		"short domain": {body: mp4test.Box(meanBox, []byte("ab")), want: [2]string{}},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()

			field, text := freeform(tt.body)
			assert.Equal(t, tt.want, [2]string{field, text})
		})
	}
}
