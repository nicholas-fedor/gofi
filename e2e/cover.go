// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

//go:build e2e

package e2e

import (
	"bytes"
	"context"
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

	"github.com/nicholas-fedor/gofi/internal/media"
)

// Covered library fixtures: MP3 files of silent frames after an ID3v2.3 tag that names the track
// and holds the album's front cover. The frames are the ones the fake station streams.
const (
	// id3Version is the major version of the ID3v2 tags, 2.3, which every tag reader takes.
	id3Version = 3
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

// SeedCoverLibrary writes albums into the sandbox's music folder as MP3 files whose tags carry
// a front cover in one color. It makes that folder the library folder and indexes it with gofi
// local scan.
//
// Parameters:
//   - ctx: bounds the commands.
//   - sb: the sandbox.
//   - albums: the albums. Their tracks are silent MP3 audio, about 17 kilobytes a second, so
//     a minute or two keeps them small.
//   - cover: the color of every album's cover.
//
// Returns:
//   - error: the write or command failure.
func SeedCoverLibrary(ctx context.Context, sb *Sandbox, albums []Album, cover color.RGBA) error {
	err := WriteCoverLibrary(sb.Music, albums, cover)
	if err != nil {
		return err
	}

	return indexLibrary(ctx, sb)
}

// WriteCoverLibrary writes each track as dir/Artist/Album/NN Title.mp3, which holds silent frames
// after an ID3v2.3 tag. gofi reads the title, artist, album artist, album, year and track number
// from the tag. The tag holds a PNG front cover of one color, as a tagger embeds one.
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
			file := append(id3v2(album, track, picture), silence(album.Tracks[track].Length)...)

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
		_, _ = frames.Write(id3Frame(text[0], utf16Text(text[1])))
	}

	picture := append([]byte{id3Latin1}, "image/png\x00"...)

	picture = append(picture, id3FrontCover, 0)
	_, _ = frames.Write(id3Frame("APIC", append(picture, cover...)))

	tag := append([]byte("ID3"), id3Version, 0, 0)

	return append(append(tag, syncsafe(frames.Len())...), frames.Bytes()...)
}

// id3Frame returns one ID3v2.3 frame, without flags.
//
// Parameters:
//   - id: the frame's four-letter ID.
//   - body: the frame's content.
//
// Returns:
//   - []byte: the frame, header included.
func id3Frame(id string, body []byte) []byte {
	frame := make([]byte, 0, id3HeaderSize+len(body))

	frame = append(frame, id...)
	frame = binary.BigEndian.AppendUint32(frame, uint32(len(body))) //nolint:gosec // Fixture frames are small.

	return append(append(frame, 0, 0), body...)
}

// silence returns silent MPEG-1 Layer III frames for at least length.
//
// Parameters:
//   - length: how long the frames play.
//
// Returns:
//   - []byte: the frames.
func silence(length time.Duration) []byte {
	frames := (media.FrameCount(length, mp3Rate) + mp3FrameSamples - 1) / mp3FrameSamples

	return bytes.Repeat(silentFrame(), frames)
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

// syncsafe returns an ID3v2 tag's size in four bytes of seven bits each.
//
// Parameters:
//   - size: the size of the tag's frames.
//
// Returns:
//   - []byte: the size.
func syncsafe(size int) []byte {
	var out [syncsafeBytes]byte

	for i := range out {
		out[len(out)-1-i] = byte(size >> (syncsafeBits * i) & syncsafeMask)
	}

	return out[:]
}

// utf16Text returns the content of an ID3v2.3 text frame: its encoding, then the text in UTF-16
// with a byte order mark. Any name then reads back as written.
//
// Parameters:
//   - text: the text.
//
// Returns:
//   - []byte: the content.
func utf16Text(text string) []byte {
	out := []byte{id3UTF16, 0xFF, 0xFE}

	for _, unit := range utf16.Encode([]rune(text)) {
		out = binary.LittleEndian.AppendUint16(out, unit)
	}

	return out
}
