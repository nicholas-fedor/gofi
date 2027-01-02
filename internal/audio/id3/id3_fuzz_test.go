// Copyright (c) Nicholas Fedor 2027 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package id3

import (
	"bytes"
	"slices"
	"testing"
	"testing/iotest"

	"github.com/nicholas-fedor/gofi/internal/audio/id3/id3test"
)

// FuzzFrames checks that a tag gives the same frames from a file that can seek and from one that cannot, and
// that no text or picture of its frames panics.
//
// The seed corpus has a tag of each version, with text in each encoding, a picture, an extended header, and
// unsynchronised content.
func FuzzFrames(f *testing.F) {
	picture := "\x00image/png\x00\x03\x00\x89PNG"

	f.Add(id3test.Tag(2, 0, id3test.Frame(2, "TT2", 0, "\x00Teardrop"), id3test.Frame(2, "PIC", 0, "\x00PNG\x03\x00\x89PNG")))
	f.Add(id3test.Tag(3, flagExtended, []byte{0, 0, 0, 2, 0, 0}, id3test.Frame(3, "TIT2", 0, "\x01\xff\xfeT\x00")))
	f.Add(id3test.Tag(3, flagUnsynced, id3test.Frame(3, "APIC", 0, picture+"\xff\x00\xe0")))
	f.Add(id3test.Tag(4, 0, id3test.Frame(4, "TCON", 0, "\x03(17)Rock"), id3test.Frame(4, "TXXX", flagLength4, "\x00\x00\x00\x03\x00N\x00t")))
	f.Add(id3test.Tag(4, flagUnsynced, id3test.Frame(4, "USLT", 0, "\x02eng\x00\x00\x00a"), id3test.Frame(4, "APIC", 0, picture)))

	f.Fuzz(func(t *testing.T, data []byte) {
		seekable, err := read(bytes.NewReader(data), every)
		if err != nil {
			t.Fatalf("read from memory: %v", err)
		}

		streamed, err := read(iotest.HalfReader(bytes.NewReader(data)), every)
		if err != nil {
			t.Fatalf("read as a stream: %v", err)
		}

		if !slices.Equal(seekable, streamed) {
			t.Fatalf("read %q, and %q as a stream", seekable, streamed)
		}

		for frame := range Frames(bytes.NewReader(data), every) {
			_, _ = frame.UserText()
			_, _ = frame.Picture()
			_, _ = frame.Lyrics(), Genre(frame.Text())
		}
	})
}
