// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

//go:build e2e

package e2e

import (
	"bytes"
	"context"
	"encoding/binary"
	"fmt"
	"os"
	"path/filepath"
	"time"
)

// Album is an album of a fixture library.
type Album struct {
	// Title is the album title.
	Title string
	// Artist is the album artist and the artist of every track.
	Artist string
	// Tracks lists the tracks in order.
	Tracks []Track
	// Year is the release year.
	Year int
	// Plays is how many times a fake music server says the album was played, which orders its
	// most played list. Local files keep no play counts, so the library ignores it.
	Plays int
}

// Track is a track of a fixture album.
type Track struct {
	// Title is the track title.
	Title string
	// Length is how long the track plays.
	Length time.Duration
}

// wavHeader is the canonical header of a PCM WAV file with one data chunk.
type wavHeader struct {
	// RIFF is the file's chunk ID.
	RIFF [4]byte
	// Size is the size of the rest of the RIFF chunk.
	Size uint32
	// WAVE is the RIFF form type.
	WAVE [4]byte
	// Fmt is the format chunk's ID.
	Fmt [4]byte
	// FmtSize is the size of the rest of the format chunk.
	FmtSize uint32
	// Format is the sample format.
	Format uint16
	// Channels is the channel count.
	Channels uint16
	// Rate is the sample rate.
	Rate uint32
	// ByteRate is the bytes per second.
	ByteRate uint32
	// Align is the bytes per frame.
	Align uint16
	// Bits is the bits per sample.
	Bits uint16
	// Data is the data chunk's ID.
	Data [4]byte
	// DataSize is the size of the samples.
	DataSize uint32
}

// WAV fixture format: 8-bit mono at 8 kHz keeps a minute of silence under half a megabyte.
const (
	// wavRate is the sample rate.
	wavRate = 8000
	// wavBits is the bits per sample.
	wavBits = 8
	// wavKbps is the bitrate of the mono samples, in kilobits per second.
	wavKbps = wavRate * wavBits / 1000
	// wavPCM is the format code of integer PCM.
	wavPCM = 1
	// wavSilence is the 8-bit unsigned PCM value of silence.
	wavSilence = 0x80
	// wavHeaderSize is the size of wavHeader.
	wavHeaderSize = 44
	// wavChunkHeader is the size of a chunk's ID and size.
	wavChunkHeader = 8
	// wavFmtSize is the size of the rest of a PCM format chunk.
	wavFmtSize = 16
	// id3Size is the size of an ID3v1 tag.
	id3Size = 128
	// id3Field is the size of the ID3v1 title, artist and album fields.
	id3Field = 30
	// id3NoGenre is the ID3v1 genre byte for no genre.
	id3NoGenre = 0xff
)

// DefaultLibrary returns a small library of three albums by two artists, with tracks a few
// minutes long.
//
// Returns:
//   - []Album: the albums.
//
//nolint:mnd // Release years are fixture data.
func DefaultLibrary() []Album {
	return []Album{
		{Title: "Mezzanine", Artist: "Massive Attack", Year: 1998, Plays: 0, Tracks: []Track{
			{Title: "Angel", Length: 6*time.Minute + 19*time.Second},
			{Title: "Risingson", Length: 4*time.Minute + 58*time.Second},
			{Title: "Teardrop", Length: 5*time.Minute + 29*time.Second},
		}},
		{Title: "Blue Lines", Artist: "Massive Attack", Year: 1991, Plays: 0, Tracks: []Track{
			{Title: "Safe from Harm", Length: 5*time.Minute + 18*time.Second},
			{Title: "Unfinished Sympathy", Length: 5*time.Minute + 8*time.Second},
		}},
		{Title: "Homogenic", Artist: "Björk", Year: 1997, Plays: 0, Tracks: []Track{
			{Title: "Hunter", Length: 4*time.Minute + 15*time.Second},
			{Title: "Jóga", Length: 5*time.Minute + 5*time.Second},
		}},
	}
}

// SeedLibrary writes albums into the sandbox's music folder. It makes that folder the library
// folder and indexes it with gofi local scan.
//
// Parameters:
//   - ctx: bounds the commands.
//   - sb: the sandbox.
//   - albums: the albums, such as [DefaultLibrary].
//
// Returns:
//   - error: the write or command failure.
func SeedLibrary(ctx context.Context, sb *Sandbox, albums []Album) error {
	err := WriteLibrary(sb.Music, albums)
	if err != nil {
		return err
	}

	return indexLibrary(ctx, sb)
}

// indexLibrary makes the sandbox's music folder the library folder and indexes it with gofi
// local scan.
//
// Parameters:
//   - ctx: bounds the commands.
//   - sb: the sandbox.
//
// Returns:
//   - error: the command failure.
func indexLibrary(ctx context.Context, sb *Sandbox) error {
	_, err := sb.Run(ctx, "", "config", "set", "local.paths", sb.Music)
	if err != nil {
		return err
	}

	_, err = sb.Run(ctx, "", "local", "scan")

	return err
}

// RemoteLibrary returns albums for a fake music server, newest first, which share an artist
// with [DefaultLibrary] but no album.
//
// Returns:
//   - []Album: the albums.
//
//nolint:mnd // Release years are fixture data.
func RemoteLibrary() []Album {
	return []Album{
		{Title: "Geogaddi", Artist: "Boards of Canada", Year: 2002, Plays: 3, Tracks: []Track{
			{Title: "Music Is Math", Length: 5*time.Minute + 21*time.Second},
			{Title: "Dawn Chorus", Length: 3*time.Minute + 53*time.Second},
		}},
		{Title: "Heligoland", Artist: "Massive Attack", Year: 2010, Plays: 7, Tracks: []Track{
			{Title: "Paradise Circus", Length: 4*time.Minute + 57*time.Second},
		}},
	}
}

// WriteLibrary writes each track as dir/Artist/Album/NN Title.wav: silence with an ID3v1 tag
// that gofi reads the title, artist, album, year and track number from. Each album is dated an
// hour before the one ahead of it, so gofi lists recently added albums in the given order.
//
// Parameters:
//   - dir: the library folder.
//   - albums: the albums, newest first.
//
// Returns:
//   - error: the write failure.
func WriteLibrary(dir string, albums []Album) error {
	newest := time.Date(2026, time.January, 1, 0, 0, 0, 0, time.UTC)

	for index, album := range albums {
		folder := filepath.Join(dir, album.Artist, album.Title)
		added := newest.Add(-time.Duration(index) * time.Hour)

		err := os.MkdirAll(folder, dirMode)
		if err != nil {
			return fmt.Errorf("write library: %w", err)
		}

		for track := range album.Tracks {
			name := filepath.Join(folder, fmt.Sprintf("%02d %s.wav", track+1, album.Tracks[track].Title))

			err = os.WriteFile(name, wavFile(&album, track), fileMode)
			if err != nil {
				return fmt.Errorf("write library: %w", err)
			}

			err = os.Chtimes(name, added, added)
			if err != nil {
				return fmt.Errorf("write library: %w", err)
			}
		}
	}

	return nil
}

// frameCount returns how many frames play for length at rate. Fixtures last minutes, so the
// product stays well inside an int64.
//
// Parameters:
//   - length: how long the frames play.
//   - rate: the frames a second.
//
// Returns:
//   - int: the frames, rounded down.
func frameCount(length time.Duration, rate int) int {
	return int(length * time.Duration(rate) / time.Second)
}

// wavFile returns a silent WAV file for one track of an album, followed by its ID3v1 tag.
//
// Parameters:
//   - album: the album.
//   - index: the track's index in the album.
//
// Returns:
//   - []byte: the file.
func wavFile(album *Album, index int) []byte {
	samples := uint32(frameCount(album.Tracks[index].Length, wavRate)) //nolint:gosec // Fixtures are short.
	header := wavHeader{
		RIFF: [4]byte{'R', 'I', 'F', 'F'}, Size: wavHeaderSize - wavChunkHeader + samples,
		WAVE: [4]byte{'W', 'A', 'V', 'E'}, Fmt: [4]byte{'f', 'm', 't', ' '}, FmtSize: wavFmtSize,
		Format: wavPCM, Channels: 1, Rate: wavRate, ByteRate: wavRate, Align: 1, Bits: wavBits,
		Data: [4]byte{'d', 'a', 't', 'a'}, DataSize: samples,
	}

	var file bytes.Buffer

	file.Grow(wavHeaderSize + int(samples) + id3Size)

	// Writes to a bytes.Buffer only fail when memory runs out, which panics first.
	_ = binary.Write(&file, binary.LittleEndian, &header) //nolint:errcheck // See above.
	_, _ = file.Write(bytes.Repeat([]byte{wavSilence}, int(samples)))
	_, _ = file.Write(id3v1(album, index))

	return file.Bytes()
}

// id3v1 returns the ID3v1.1 tag of one track of an album. Text is stored as UTF-8 and cut to
// fit its field.
//
// Parameters:
//   - album: the album.
//   - index: the track's index in the album.
//
// Returns:
//   - []byte: the 128-byte tag.
func id3v1(album *Album, index int) []byte {
	var tag [id3Size]byte

	copy(tag[0:3], "TAG")
	copy(tag[3:3+id3Field], album.Tracks[index].Title)
	copy(tag[33:33+id3Field], album.Artist)
	copy(tag[63:63+id3Field], album.Title)
	copy(tag[93:97], fmt.Sprintf("%04d", album.Year))

	tag[126] = byte(index + 1) //nolint:gosec // Fixture albums hold fewer than 256 tracks.
	tag[127] = id3NoGenre

	return tag[:]
}
