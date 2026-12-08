// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package hls

import (
	"testing"
)

// FuzzID3Title feeds arbitrary bytes to the ID3 reader, as the segments of a station's stream
// can start with. It checks that the reader reads a title without panicking, even when the
// frames and their encodings lie.
//
// The seed corpus holds ID3v2.3 and ID3v2.4 tags with Latin-1, UTF-16 and UTF-8 title frames,
// an extended header and a footer.
func FuzzID3Title(f *testing.F) {
	frame := func(id string, body []byte) []byte {
		return append(append([]byte(id), 0, 0, 0, byte(len(body)), 0, 0), body...)
	}

	tag := func(version, flags byte, frames ...[]byte) []byte {
		var body []byte
		for _, fr := range frames {
			body = append(body, fr...)
		}

		return append([]byte{'I', 'D', '3', version, 0, flags, 0, 0, byte(len(body) >> 7), byte(len(body) & 0x7f)}, body...)
	}

	f.Add(tag(3, 0, frame("TIT2", []byte("\x00Teardrop")), frame("TPE1", []byte("\x00Massive Attack"))))
	f.Add(tag(4, 0, frame("TIT2", []byte("\x01\xff\xfeT\x00e\x00"))))
	f.Add(tag(4, 0x10, frame("TIT2", []byte("\x03Jóga"))))
	f.Add(tag(4, 0x40, []byte{0, 0, 0, 6, 1, 0}, frame("TIT2", []byte("\x00x"))))

	f.Fuzz(func(t *testing.T, data []byte) {
		_ = id3Title(data)
	})
}
