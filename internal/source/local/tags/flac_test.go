// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package tags

import (
	"bytes"
	"encoding/base64"
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/internal/audio"
	"github.com/nicholas-fedor/gofi/internal/audio/flactest"
	"github.com/nicholas-fedor/gofi/internal/catalog"

	"github.com/nicholas-fedor/flac-decoder/metadata"
)

// flacOf returns a FLAC file of one frame with metadata blocks.
//
// Parameters:
//   - blocks: the blocks after STREAMINFO.
//
// Returns:
//   - []byte: the file.
func flacOf(blocks ...flactest.Block) []byte {
	made := flactest.File{
		Sample: nil, Metadata: blocks, Rate: 44_100, Channels: 1, BlockSize: 16, Samples: 16,
	}

	file, _ := made.Encode()

	return file
}

// oggFLAC returns the Ogg FLAC fixture of the audio packages.
//
// Parameters:
//   - t: the test.
//
// Returns:
//   - []byte: the file.
func oggFLAC(t *testing.T) []byte {
	t.Helper()

	data, err := os.ReadFile(filepath.Join("..", "..", "..", "audio", "testdata", "flac-44k.oga"))
	require.NoError(t, err)

	return data
}

// TestFLACTags covers the tags of a FLAC file, in its own container and in Ogg. The last of several
// fields with a name counts, whatever its case. A file cut short after its comments still has them.
func TestFLACTags(t *testing.T) {
	t.Parallel()

	comments := flactest.VorbisComment
	padded := flacOf(comments("TITLE=Kept"), flactest.Block{Type: metadata.TypePadding, Body: make([]byte, 1000)})

	tests := map[string]struct {
		file []byte
		want Tags
	}{
		"every tag": {
			file: flacOf(comments("TITLE= Angel ", "Artist=Massive Attack", "album=Mezzanine", "ALBUMARTIST=Various",
				"GENRE=Trip Hop", "LYRICS=[00:01.00]line\n", "TRACKNUMBER=1/11", "DISCNUMBER=2", "DATE=1998-04-20",
				"ARTISTSORT=Attack, Massive", "REPLAYGAIN_TRACK_GAIN=-7.10 dB")),
			want: Tags{
				SortNames: catalog.SortNames{Title: "", Artist: "Attack, Massive", Album: "", AlbumArtist: ""},
				Title:     "Angel", Artist: "Massive Attack", Album: "Mezzanine", AlbumArtist: "Various", Genre: "Trip Hop",
				Lyrics: "[00:01.00]line\n", Gain: audio.Gain{TrackGain: -7.10, TrackGainKnown: true},
				Track: 1, Disc: 2, Year: 1998,
			},
		},
		"repeated field":     {file: flacOf(comments("ARTIST=First", "artist=Last")), want: Tags{Artist: "Last"}},
		"year without date":  {file: flacOf(comments("YEAR=2001")), want: Tags{Year: 2001}},
		"cut after comments": {file: padded[:len(padded)-900], want: Tags{Title: "Kept"}},
		"no comments":        {file: flacOf(), want: Tags{}},
		"in Ogg":             {file: oggFLAC(t), want: Tags{Title: "Tone", Artist: "gofi", Track: 3}},
	}

	for name, tt := range tests {
		t.Run(name, func(t *testing.T) {
			t.Parallel()

			found, err := Read(bytes.NewReader(tt.file))
			require.NoError(t, err)
			assert.Equal(t, tt.want, found)
		})
	}
}

// TestFLACCover covers which picture of a FLAC file is its cover:
//   - a front cover is the cover, even after another picture.
//   - without a front cover, the first picture is the cover.
//   - a link to a picture and an empty picture do not count.
//   - a picture in a comment counts after the picture blocks.
//   - a picture that declares more than its block holds does not count.
func TestFLACCover(t *testing.T) {
	t.Parallel()

	const other = metadata.PictureOther

	picture := func(kind metadata.PictureType, mediaType, data string) flactest.Block {
		return flactest.Block{Type: metadata.TypePicture, Body: pictureBlockOf(kind, mediaType, len(data), []byte(data))}
	}
	comment := func(block flactest.Block) flactest.Block {
		return flactest.VorbisComment("METADATA_BLOCK_PICTURE=" + base64.StdEncoding.EncodeToString(block.Body))
	}

	front := picture(metadata.PictureFrontCover, "image/png", "front")
	back := picture(other, "image/jpeg", "back")
	huge := flactest.Block{
		Type: metadata.TypePicture, Body: pictureBlockOf(metadata.PictureFrontCover, "image/png", 1<<32-1, []byte("huge")),
	}

	isFront := Picture{MediaType: "image/png", Data: []byte("front")}
	isBack := Picture{MediaType: "image/jpeg", Data: []byte("back")}

	tests := map[string]struct {
		blocks []flactest.Block
		want   Picture
	}{
		"front after another":  {blocks: []flactest.Block{back, front}, want: isFront},
		"no front":             {blocks: []flactest.Block{back, picture(other, "image/png", "later")}, want: isBack},
		"link":                 {blocks: []flactest.Block{picture(metadata.PictureFrontCover, "-->", "http://x"), back}, want: isBack},
		"empty":                {blocks: []flactest.Block{picture(metadata.PictureFrontCover, "image/png", ""), back}, want: isBack},
		"in a comment":         {blocks: []flactest.Block{comment(front)}, want: isFront},
		"front in a comment":   {blocks: []flactest.Block{back, comment(front)}, want: isFront},
		"too long":             {blocks: []flactest.Block{huge}, want: Picture{}},
		"too long in comment":  {blocks: []flactest.Block{comment(huge)}, want: Picture{}},
		"without any pictures": {blocks: nil, want: Picture{}},
	}

	for name, tt := range tests {
		t.Run(name, func(t *testing.T) {
			t.Parallel()

			cover, err := Cover(bytes.NewReader(flacOf(tt.blocks...)))
			require.NoError(t, err)
			assert.Equal(t, tt.want, cover)
		})
	}
}

// TestIsFLAC covers which files the FLAC tags are read from. A FLAC file behind an ID3v2 tag, an Ogg
// stream of another codec, and a file too short to tell are not among them.
func TestIsFLAC(t *testing.T) {
	t.Parallel()

	flac := flacOf()

	for name, tt := range map[string]struct {
		file []byte
		want bool
	}{
		"FLAC":         {file: flac, want: true},
		"FLAC in Ogg":  {file: oggFLAC(t), want: true},
		"behind ID3v2": {file: append([]byte("ID3\x04\x00\x00\x00\x00\x00\x00"), flac...), want: false},
		"Vorbis":       {file: oggOf(append([]byte("\x03vorbis"), flactest.VorbisComment().Body...), 1), want: false},
		"short":        {file: flac[:3], want: false},
		"empty":        {file: nil, want: false},
	} {
		assert.Equal(t, tt.want, isFLAC(tt.file), name)
	}
}

// TestYear covers the years of dates in the forms that files have.
func TestYear(t *testing.T) {
	t.Parallel()

	for date, want := range map[string]int{
		"1998": 1998, "1998-04-20": 1998, "1998-04-20T00:00:00Z": 1998, "19980420": 1998,
		"": 0, "98": 0, "20/04/1998": 0, "-199": 0, "none": 0,
	} {
		assert.Equal(t, want, year(date), date)
	}
}
