// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package id3

import (
	"testing"

	"github.com/stretchr/testify/assert"
)

// TestPicture covers the pictures of ID3v2.2 and of the later versions, and frames cut short.
func TestPicture(t *testing.T) {
	t.Parallel()

	for name, tt := range map[string]struct {
		body  string
		want  Picture
		short bool
		ok    bool
	}{
		"later":             {body: "\x00image/png\x00\x03cover\x00data", want: Picture{MediaType: "image/png", Data: []byte("data"), Type: 3}, ok: true},
		"UTF-16":            {body: "\x01image/png\x00\x03\xff\xfec\x00\x00\x00data", want: Picture{MediaType: "image/png", Data: []byte("data"), Type: 3}, ok: true},
		"later link":        {body: "\x00-->\x00\x00\x00http://x", want: Picture{MediaType: "-->", Data: []byte("http://x"), Type: 0}, ok: true},
		"without data":      {body: "\x00image/png\x00\x03cover\x00"},
		"without a type":    {body: "\x00image/png\x00"},
		"without a NUL":     {body: "\x00image/png"},
		"empty":             {body: ""},
		"v2.2 JPEG":         {body: "\x00JPG\x03\x00data", short: true, want: Picture{MediaType: "image/jpeg", Data: []byte("data"), Type: 3}, ok: true},
		"v2.2 PNG":          {body: "\x00PNG\x00\x00data", short: true, want: Picture{MediaType: "image/png", Data: []byte("data"), Type: 0}, ok: true},
		"v2.2 link":         {body: "\x00-->\x03\x00http://x", short: true, want: Picture{MediaType: "-->", Data: []byte("http://x"), Type: 3}, ok: true},
		"v2.2 cut format":   {body: "\x00JP", short: true},
		"v2.2 without type": {body: "\x00JPG", short: true},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()

			found, ok := Frame{ID: "APIC", body: []byte(tt.body), short: tt.short}.Picture()

			assert.Equal(t, tt.ok, ok)

			if tt.ok {
				assert.Equal(t, tt.want, found)
			}
		})
	}
}
