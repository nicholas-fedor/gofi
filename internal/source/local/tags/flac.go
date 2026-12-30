// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package tags

import (
	"cmp"
	"encoding/base64"
	"strconv"
	"strings"

	"github.com/nicholas-fedor/gofi/internal/audio"
	"github.com/nicholas-fedor/gofi/internal/audio/header"

	"github.com/nicholas-fedor/flac-decoder/metadata"
)

// yearDigits is how many digits of a date give its year.
const yearDigits = 4

// isFLAC reports whether a file is FLAC, in its own container or in Ogg. A file with an ID3v2 tag in
// front counts as one of the other formats, since that tag is the one to read.
//
// Parameters:
//   - head: the file's start.
//
// Returns:
//   - bool: whether it is.
func isFLAC(head []byte) bool {
	codec := header.Sniff(head)

	return codec == audio.CodecFLAC || codec == audio.CodecOggFLAC
}

// flacBlocks reads metadata blocks of a FLAC file.
//
// Parameters:
//   - src: the file.
//   - types: the types of the blocks to read.
//
// Returns:
//   - metadata.Blocks: the blocks, up to where the metadata is damaged.
//   - error: the failure to read the file.
func flacBlocks(src *watchedFile, types ...metadata.Type) (metadata.Blocks, error) {
	err := src.rewind()
	if err != nil {
		return metadata.Blocks{}, err
	}

	blocks, err := metadata.Read(src, types...)
	if err != nil && src.err != nil {
		return metadata.Blocks{}, src.failure()
	}

	return blocks, nil
}

// flacCover picks the cover from the pictures of a FLAC file. It takes the first front cover, or else
// the first picture. A picture given only as a link does not count.
//
// Parameters:
//   - src: the file.
//
// Returns:
//   - Picture: the cover, or the zero Picture for a file without a picture.
//   - error: the failure to read the file.
func flacCover(src *watchedFile) (Picture, error) {
	blocks, err := flacBlocks(src, metadata.TypePicture, metadata.TypeVorbisComment)
	if err != nil {
		return Picture{}, err
	}

	var cover Picture

	for _, found := range append(blocks.Pictures, commentPictures(blocks.VorbisComment)...) {
		_, linked := found.URI()
		if linked || len(found.Data) == 0 {
			continue
		}

		picture := Picture{MediaType: found.MediaType, Data: found.Data}
		if found.Type == metadata.PictureFrontCover {
			return picture, nil
		}

		if cover.Data == nil {
			cover = picture
		}
	}

	return cover, nil
}

// commentPictures parses the pictures in Vorbis comments, which are in base64. Ogg files keep them there.
//
// Parameters:
//   - comments: the comments.
//
// Returns:
//   - []metadata.Picture: the well-formed pictures.
func commentPictures(comments metadata.VorbisComment) []metadata.Picture {
	var pictures []metadata.Picture

	for _, value := range comments.Values(pictureKey) {
		block, err := base64.StdEncoding.DecodeString(value)
		if err != nil {
			continue
		}

		picture, err := metadata.ParsePicture(block)
		if err == nil {
			pictures = append(pictures, picture)
		}
	}

	return pictures
}

// flacTags reads the Vorbis comments of a FLAC file. Of comments with the same name, the last one
// counts, as in the files the tag library reads.
//
// Parameters:
//   - src: the file.
//
// Returns:
//   - Tags: the tags.
//   - error: the failure to read the file.
func flacTags(src *watchedFile) (Tags, error) {
	blocks, err := flacBlocks(src, metadata.TypeVorbisComment)
	if err != nil {
		return Tags{}, err
	}

	fields := make(map[string]string, len(blocks.VorbisComment.Fields))
	raw := make(map[string]any, len(blocks.VorbisComment.Fields))

	for _, field := range blocks.VorbisComment.Fields {
		name := strings.ToLower(field.Name)

		fields[name], raw[name] = field.Value, field.Value
	}

	text := func(name string) string { return strings.TrimSpace(fields[name]) }

	return Tags{
		SortNames: sortNames(raw), Title: text("title"), Artist: text("artist"), Album: text("album"),
		AlbumArtist: text("albumartist"), Genre: text("genre"), Lyrics: fields["lyrics"], Gain: gain(raw),
		Track: leadingNumber(fields["tracknumber"]), Disc: leadingNumber(fields["discnumber"]),
		Year: year(cmp.Or(text("date"), text("year"))),
	}, nil
}

// year returns the year a date starts with, such as that of "2006-01-02".
//
// Parameters:
//   - date: the date.
//
// Returns:
//   - int: the year, or 0 for a date that does not start with four digits.
func year(date string) int {
	number, err := strconv.ParseUint(date[:min(len(date), yearDigits)], 10, 16)
	if err != nil || len(date) < yearDigits {
		return 0
	}

	return int(number)
}
