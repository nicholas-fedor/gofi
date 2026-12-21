// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package fixture

import (
	"bytes"
	"encoding/binary"
	"fmt"
	"image"
	"image/color"
	"image/png"
	"os"
	"path/filepath"
	"strconv"
	"time"
	"unicode/utf16"
)

// The covered library's fixtures are MP3 files of silent frames after an ID3v2.3 tag, which has the
// track's details and the album's front cover. The frames are the ones the fake station streams.
const (
	// ID3Version is the major version of the ID3v2 tags, which is 2.3, which every tag reader
	// takes.
	ID3Version = 3
	// id3HeaderSize is the size of an ID3v2 tag's header and of each of its frames' headers.
	id3HeaderSize = 10
	// id3UTF16 marks a text in UTF-16 with a byte order mark.
	id3UTF16 = 1
	// id3Latin1 marks a text in ISO-8859-1, such as a picture's media type.
	id3Latin1 = 0
	// id3FrontCover is the picture type of a front cover.
	id3FrontCover = 3
	// syncsafeBytes is how many bytes an ID3v2 tag's size takes.
	syncsafeBytes = 4
	// syncsafeBits is how many bits of each byte of an ID3v2 tag's size count.
	syncsafeBits = 7
	// syncsafeMask keeps the counted bits of one byte of a size.
	syncsafeMask = 1<<syncsafeBits - 1
	// coverSide is the side in pixels of a fixture cover.
	coverSide = 16
	// mp3Rate is the sample rate of the silent frames.
	mp3Rate = 44100
	// mp3FrameSamples is how many samples one MPEG-1 Layer III frame holds.
	mp3FrameSamples = 1152
)

// A silent MPEG-1 Layer III frame at 128 kbps and 44.1 kHz in mono.
const (
	// FrameSize is the size of one frame, which is 144 * 128,000 / 44,100 bytes, without padding.
	FrameSize = 417
	// frameSync is the first byte of a frame header, which starts the sync word.
	frameSync = 0xFF
	// frameVersion ends the sync word and names MPEG-1 Layer III without CRC.
	frameVersion = 0xFB
	// frameRate names 128 kbps at 44.1 kHz without padding.
	frameRate = 0x90
	// frameMode names mono.
	frameMode = 0xC0
	// MPEGType is the media type of a stream of these frames.
	MPEGType = "audio/mpeg"
)

// WriteCoverLibrary writes each track as dir/Artist/Album/NN Title.mp3, a file of silent frames
// after an ID3v2.3 tag. gofi reads the title, artist, album artist, album, year, and track number
// from the tag. The tag includes a PNG front cover of one color.
//
// Parameters:
//   - dir: the library folder.
//   - albums: the albums.
//   - cover: the color of every album's cover.
//
// Returns:
//   - error: the write failure.
func WriteCoverLibrary(dir string, albums []Album, cover color.RGBA) error {
	picture, err := solidPNG(cover)
	if err != nil {
		return fmt.Errorf("write library: %w", err)
	}

	for index := range albums {
		album := &albums[index]
		folder := filepath.Join(dir, album.Artist, album.Title)

		err = os.MkdirAll(folder, dirMode)
		if err != nil {
			return fmt.Errorf("write library: %w", err)
		}

		for track := range album.Tracks {
			name := filepath.Join(folder, fmt.Sprintf("%02d %s.mp3", track+1, album.Tracks[track].Title))
			file := append(id3v2(album, track, picture), Silence(album.Tracks[track].Length)...)

			err = os.WriteFile(name, file, fileMode)
			if err != nil {
				return fmt.Errorf("write library: %w", err)
			}
		}
	}

	return nil
}

// id3v2 returns the ID3v2.3 tag of one track of an album, with the album's cover.
//
// Parameters:
//   - album: the album.
//   - index: the track's index in the album.
//   - cover: the encoded front cover.
//
// Returns:
//   - []byte: the tag, header included.
func id3v2(album *Album, index int, cover []byte) []byte {
	var frames bytes.Buffer

	// Writes to a bytes.Buffer only fail when memory runs out, which panics first.
	for _, text := range [][2]string{
		{"TIT2", album.Tracks[index].Title},
		{"TPE1", album.Artist},
		{"TPE2", album.Artist},
		{"TALB", album.Title},
		{"TYER", fmt.Sprintf("%04d", album.Year)},
		{"TRCK", strconv.Itoa(index + 1)},
	} {
		_, _ = frames.Write(ID3Frame(text[0], UTF16Text(text[1])))
	}

	picture := append([]byte{id3Latin1}, "image/png\x00"...)

	picture = append(picture, id3FrontCover, 0)
	_, _ = frames.Write(ID3Frame("APIC", append(picture, cover...)))

	tag := append([]byte("ID3"), ID3Version, 0, 0)

	return append(append(tag, Syncsafe(frames.Len())...), frames.Bytes()...)
}

// ID3Frame returns one ID3v2.3 frame, without flags.
//
// Parameters:
//   - id: the frame's four-letter ID.
//   - body: the frame's content.
//
// Returns:
//   - []byte: the frame, header included.
func ID3Frame(id string, body []byte) []byte {
	frame := make([]byte, 0, id3HeaderSize+len(body))

	frame = append(frame, id...)
	frame = binary.BigEndian.AppendUint32(frame, uint32(len(body))) //nolint:gosec // Fixture frames are small.

	return append(append(frame, 0, 0), body...)
}

// Silence returns silent MPEG-1 Layer III frames for at least length.
//
// Parameters:
//   - length: how long the frames play.
//
// Returns:
//   - []byte: the frames.
func Silence(length time.Duration) []byte {
	frames := (frameCount(length, mp3Rate) + mp3FrameSamples - 1) / mp3FrameSamples

	return bytes.Repeat(SilentFrame(), frames)
}

// solidPNG returns a square PNG image in one color.
//
// Parameters:
//   - fill: the color.
//
// Returns:
//   - []byte: the encoded image.
//   - error: the encoding failure.
func solidPNG(fill color.RGBA) ([]byte, error) {
	img := image.NewRGBA(image.Rect(0, 0, coverSide, coverSide))

	for y := range coverSide {
		for x := range coverSide {
			img.SetRGBA(x, y, fill)
		}
	}

	var out bytes.Buffer

	err := png.Encode(&out, img)
	if err != nil {
		return nil, fmt.Errorf("encode cover: %w", err)
	}

	return out.Bytes(), nil
}

// Syncsafe returns an ID3v2 tag's size in four bytes of seven bits each.
//
// Parameters:
//   - size: the size of the tag's frames.
//
// Returns:
//   - []byte: the size.
func Syncsafe(size int) []byte {
	var out [syncsafeBytes]byte

	for i := range out {
		out[len(out)-1-i] = byte(size >> (syncsafeBits * i) & syncsafeMask)
	}

	return out[:]
}

// UTF16Text returns the content of an ID3v2.3 text frame. It is the encoding and then the text in
// UTF-16 with a byte order mark, in which any name reads back as written.
//
// Parameters:
//   - text: the text.
//
// Returns:
//   - []byte: the content.
func UTF16Text(text string) []byte {
	out := []byte{id3UTF16, 0xFF, 0xFE}

	for _, unit := range utf16.Encode([]rune(text)) {
		out = binary.LittleEndian.AppendUint16(out, unit)
	}

	return out
}

// SilentFrame returns one MPEG-1 Layer III frame of silence. It has a header for 128 kbps at 44.1
// kHz in mono without CRC or padding. The side information and main data after it are zeros, which
// decode to silence.
//
// Returns:
//   - []byte: the frame.
func SilentFrame() []byte {
	frame := make([]byte, 0, FrameSize)

	frame = append(frame, frameSync, frameVersion, frameRate, frameMode)

	return append(frame, make([]byte, FrameSize-len(frame))...)
}
