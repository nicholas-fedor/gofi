// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package tags

import (
	"bytes"
	"context"
	"io"

	"github.com/nicholas-fedor/gofi/internal/audio"
	"github.com/nicholas-fedor/gofi/internal/audio/header"
	"github.com/nicholas-fedor/gofi/internal/audio/mp4"
	"github.com/nicholas-fedor/gofi/internal/catalog"

	"github.com/nicholas-fedor/mp3-decoder/container"
)

// Tags are what a file's tags say of its track. A text is "" and a number is 0 when the file has no
// such tag.
type Tags struct {
	// SortNames are the sort tags, such as ARTISTSORT.
	SortNames catalog.SortNames
	// Title is the track's title.
	Title string
	// Artist is the track's artist.
	Artist string
	// Album is the album's title.
	Album string
	// AlbumArtist is the album's artist.
	AlbumArtist string
	// Genre is the track's genre.
	Genre string
	// Lyrics are the track's lyrics, as plain text or LRC.
	Lyrics string
	// Gain is the ReplayGain data, with the values the tags do not give flagged.
	Gain audio.Gain
	// Track is the track's number on its disc.
	Track int
	// Disc is the disc's number in the album.
	Disc int
	// Year is the year of the release.
	Year int
}

// format reads the tags of one kind of file. Its functions take the file at its start. They keep what comes
// before damage, and the file keeps the failure of a read.
type format struct {
	// fields adds the tags to the fields.
	fields func(src *watchedFile, found fields)
	// cover offers the pictures to the choice.
	cover func(src *watchedFile, choice *coverChoice)
}

// Cover reads the cover in a file's tags. It is the front cover when the file says which picture that
// is.
//
// Parameters:
//   - ctx: checked before each read.
//   - file: the file, at any offset.
//
// Returns:
//   - Picture: the cover, or the zero Picture for a file whose tags are missing, malformed, or
//     without a picture.
//   - error: ctx's error or the failure to read the file, which may have tags that a later read finds.
func Cover(ctx context.Context, file io.ReadSeeker) (Picture, error) {
	src := &watchedFile{ReadSeeker: file, ctx: ctx, err: nil}

	var choice coverChoice

	detect(src).cover(src, &choice)

	if src.err != nil {
		return Picture{}, src.failure()
	}

	return choice.cover, nil
}

// Read reads a file's tags. It leaves a picture out.
//
// Parameters:
//   - ctx: checked before each read.
//   - file: the file, at any offset.
//
// Returns:
//   - Tags: the tags, up to where they are damaged, or the zero Tags for a file without any.
//   - error: ctx's error or the failure to read the file, which may have tags that a later read finds.
func Read(ctx context.Context, file io.ReadSeeker) (Tags, error) {
	src := &watchedFile{ReadSeeker: file, ctx: ctx, err: nil}

	found := make(fields)

	detect(src).fields(src, found)

	if src.err != nil {
		return Tags{}, src.failure()
	}

	return found.tags(), nil
}

// detect tells the format of a file's tags by its start, and goes back there. A file with an ID3v2 tag in
// front counts as one with ID3 tags, whatever follows the tag. A file of no other format may have an ID3v1
// tag at its end.
//
// Parameters:
//   - src: the file.
//
// Returns:
//   - format: the format.
func detect(src *watchedFile) format {
	head := src.readAt(0, make([]byte, header.SniffSize))
	src.rewind()

	codec := header.Sniff(head)

	switch {
	case codec == audio.CodecFLAC, codec == audio.CodecOggFLAC:
		return format{fields: flacFields, cover: flacCover}
	case bytes.HasPrefix(head, []byte(header.OggMagic)):
		return format{fields: oggFields, cover: oggCover}
	case container.ID3v2Size(head) > 0:
		return format{fields: id3Fields, cover: id3Cover}
	case mp4.TypeOf(head) == mp4.FileType:
		return format{fields: mp4Fields, cover: mp4Cover}
	default:
		return format{fields: id3v1Fields, cover: noCover}
	}
}
