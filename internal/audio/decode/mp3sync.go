// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package decode

import (
	"bytes"
	"errors"
	"fmt"
	"io"
	"slices"

	"github.com/nicholas-fedor/gofi/internal/audio/header"
)

// Finding the first whole frame of an MP3 stream joined partway through.
const (
	// mp3SyncWindow is the most of a stream read while looking for the first frame. It holds
	// dozens of frames at any bitrate, so a stream without a frame in it is not MP3.
	mp3SyncWindow = 64 << 10
	// mp3SyncChunk is how much is read at a time while looking.
	mp3SyncChunk = 4 << 10
	// id3Magic starts an ID3v2 tag, which go-mp3 skips on its own.
	id3Magic = "ID3"
	// mpegHeaderSize is the size of an MPEG audio frame header.
	mpegHeaderSize = 4
)

// syncMP3 starts a stream at its first whole MPEG layer III frame. A stream joined partway
// through, such as an internet radio station, starts at any byte. go-mp3 takes the first bytes
// that look like a frame header, and stops for good when they look like a layer I or II header.
// So the stream starts at the first layer III header that a second header confirms, where the
// first one's size says the next frame begins.
//
// A stream that starts with an ID3v2 tag comes back as it is, for go-mp3 to skip the tag. So does
// a stream with no confirmed frame in its first [mp3SyncWindow] bytes, for go-mp3 to refuse.
//
// Parameters:
//   - src: the stream.
//
// Returns:
//   - [io.Reader]: the stream from its first confirmed frame.
//   - error: the read failure while looking.
func syncMP3(src io.Reader) (io.Reader, error) {
	buf := make([]byte, 0, mp3SyncChunk)
	from := 0

	for len(buf) < mp3SyncWindow {
		read, err := src.Read(buf[len(buf):min(cap(buf), mp3SyncWindow)])

		buf = buf[:len(buf)+read]

		if bytes.HasPrefix(buf, []byte(id3Magic)) {
			return io.MultiReader(bytes.NewReader(buf), src), nil
		}

		at, found, next := confirmedFrame(buf, from)
		if found {
			return io.MultiReader(bytes.NewReader(buf[at:]), src), nil
		}

		from = next

		switch {
		case errors.Is(err, io.EOF):
			return bytes.NewReader(buf), nil
		case err != nil:
			return nil, fmt.Errorf("read stream: %w", err)
		default:
		}

		if len(buf) == cap(buf) {
			buf = slices.Grow(buf, mp3SyncChunk)
		}
	}

	return io.MultiReader(bytes.NewReader(buf), src), nil
}

// confirmedFrame finds the first layer III frame header in buf that a second header confirms.
//
// Parameters:
//   - buf: the bytes read so far.
//   - from: where to start looking, past the offsets already ruled out.
//
// Returns:
//   - int: where the confirmed frame starts.
//   - bool: whether one was found.
//   - int: where to look from once more bytes arrive. A header whose next frame lies beyond buf
//     is looked at again then.
func confirmedFrame(buf []byte, from int) (int, bool, int) {
	for at := from; at < len(buf); at++ {
		first, ok := header.ParseMPEGFrame(buf[at:])
		if !ok {
			continue
		}

		next := at + first.Size
		if next+mpegHeaderSize > len(buf) {
			return 0, false, at
		}

		second, ok := header.ParseMPEGFrame(buf[next:])
		if ok && second.SampleRate == first.SampleRate && second.Samples == first.Samples {
			return at, true, at
		}
	}

	// A header needs all its bytes, so the last few offsets are looked at again later.
	return 0, false, max(from, len(buf)-mpegHeaderSize+1)
}
