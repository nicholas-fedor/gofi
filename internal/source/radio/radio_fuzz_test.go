// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package radio

import (
	"bytes"
	"io"
	"testing"
	"unicode"
	"unicode/utf8"

	"github.com/nicholas-fedor/gofi/internal/audio"
)

// FuzzICYReader feeds an arbitrary stream with ICY metadata blocks every metaint bytes.
//
// It checks that the reader ends and passes on no more bytes than the stream has. It also checks
// that the reader reports only titles that are safe to show. Such a title is valid UTF-8 with no
// control characters and has from 1 to 200 bytes. The reader never repeats a title back to back.
//
// The seed corpus has a stream with a title, one with an empty and a full metadata block, a title
// with an escape sequence, one in Latin-1, and a metadata length past the end.
func FuzzICYReader(f *testing.F) {
	block := func(meta string) []byte {
		padded := make([]byte, (len(meta)+15)/16*16)
		copy(padded, meta)

		return append([]byte{byte(len(padded) / 16)}, padded...)
	}

	sound := bytes.Repeat([]byte{0xAA}, 8)

	for _, seed := range [][]byte{
		append(append(bytes.Clone(sound), block("StreamTitle='Massive Attack - Teardrop';")...), sound...),
		append(append(append(bytes.Clone(sound), 0), sound...), block("StreamTitle='"+string(bytes.Repeat([]byte("x"), 255*16))+"';")...),
		append(bytes.Clone(sound), block("StreamTitle='\x1b]52;c;aGk=\a';")...),
		append(bytes.Clone(sound), block("StreamTitle='Bj\xf6rk';")...),
		append(bytes.Clone(sound), 0xff, 'S'),
	} {
		f.Add(seed, uint16(len(sound)))
	}

	f.Fuzz(func(t *testing.T, stream []byte, metaint uint16) {
		var titles []string

		reader := newICYReader(bytes.NewReader(stream), int(metaint), func(now audio.OnAir) {
			titles = append(titles, now.Title)

			if now.Art != "" && artLink(now.Art) != now.Art {
				t.Fatalf("reported the art link %q", now.Art)
			}
		})

		out, _ := io.ReadAll(reader)
		if len(out) > len(stream) {
			t.Fatalf("passed on %d bytes of a %d byte stream", len(out), len(stream))
		}

		for i, title := range titles {
			if title == "" || len(title) > maxText || !utf8.ValidString(title) {
				t.Fatalf("reported the title %q", title)
			}

			for _, r := range title {
				if unicode.IsControl(r) {
					t.Fatalf("reported a control character in %q", title)
				}
			}

			if i > 0 && titles[i-1] == title {
				t.Fatalf("reported %q twice in a row", title)
			}
		}
	})
}
