// Copyright (c) Nicholas Fedor 2027 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package tags

import (
	"bytes"
	"encoding/binary"
	"fmt"
	"slices"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/internal/audio"
	"github.com/nicholas-fedor/gofi/internal/audio/header"
	"github.com/nicholas-fedor/gofi/internal/audio/mp4/mp4test"
	"github.com/nicholas-fedor/gofi/internal/catalog"
)

// valueOf returns a value of an item.
//
// Parameters:
//   - kind: the value's type.
//   - data: the value.
//
// Returns:
//   - []byte: the box with the value.
func valueOf(kind uint32, data string) []byte {
	return mp4test.Box(dataBox, binary.BigEndian.AppendUint32(nil, kind), make([]byte, 4), []byte(data))
}

// itemOf returns an item with one value.
//
// Parameters:
//   - item: the item's type.
//   - kind: the value's type.
//   - data: the value.
//
// Returns:
//   - []byte: the item.
func itemOf(item string, kind uint32, data string) []byte {
	return mp4test.Box(item, valueOf(kind, data))
}

// freeformOf returns a freeform item.
//
// Parameters:
//   - mean: the domain of its name.
//   - name: its name.
//   - text: its value.
//
// Returns:
//   - []byte: the item.
func freeformOf(mean, name, text string) []byte {
	version := make([]byte, versionSize)

	return mp4test.Box(freeformItem, mp4test.Box(meanBox, version, []byte(mean)), mp4test.Box(nameBox, version, []byte(name)),
		valueOf(typeUTF8, text))
}

// fileType is the box an MP4 file starts with.
//
// Returns:
//   - []byte: the box.
func fileType() []byte {
	return mp4test.Box("ftyp", []byte("M4A \x00\x00\x00\x00"))
}

// moovOf returns the movie box with tag items, after another box at each level.
//
// Parameters:
//   - items: the items.
//
// Returns:
//   - []byte: the box.
func moovOf(items ...[]byte) []byte {
	other := mp4test.Box("free", []byte("something else"))
	meta := mp4test.Box(metaType, make([]byte, versionSize), mp4test.Box("hdlr", make([]byte, 25)), other, mp4test.Box("ilst", items...))

	return mp4test.Box("moov", other, mp4test.Box("udta", other, meta))
}

// mp4Of returns an MP4 file with tag items.
//
// Parameters:
//   - items: the items.
//
// Returns:
//   - []byte: the file.
func mp4Of(items ...[]byte) []byte {
	return slices.Concat(fileType(), moovOf(items...), mp4test.Box("mdat", []byte("audio")))
}

// TestMP4Tags covers the tag items of an MP4 file, and the ways its boxes can lie. Of items with the same
// meaning, the first one counts.
func TestMP4Tags(t *testing.T) {
	t.Parallel()

	title := itemOf("\xa9nam", typeUTF8, "Angel")
	titled := Tags{Title: "Angel"}
	largeAudio := mp4test.LargeBox("mdat", []byte("data"))
	quickTime := mp4test.Box("moov", mp4test.Box("udta", mp4test.Box(metaType, mp4test.Box("hdlr", make([]byte, 25)), mp4test.Box("ilst", title))))

	tests := map[string]struct {
		file []byte
		want Tags
	}{
		"every tag": {
			file: mp4Of(title, itemOf("\xa9ART", typeUTF8, "Massive Attack"), itemOf("\xa9alb", typeUTF8, "Mezzanine"),
				itemOf("aART", typeUTF8, "Various"), itemOf("\xa9gen", typeUTF8, "Trip Hop"), itemOf("\xa9lyr", typeUTF8, "One\nTwo"),
				itemOf("\xa9day", typeUTF8, "1998-04-20T07:00:00Z"), itemOf("trkn", 0, "\x00\x00\x01\x2c\x01\x90\x00\x00"),
				itemOf("disk", 0, "\x00\x00\x00\x02\x00\x02"), itemOf("sonm", typeUTF8, "T"), itemOf("soar", typeUTF8, "A"),
				itemOf("soal", typeUTF8, "B"), itemOf("soaa", typeUTF8, "V"),
				freeformOf(itunesMean, "REPLAYGAIN_TRACK_GAIN", "-7.10 dB")),
			want: Tags{
				SortNames: catalog.SortNames{Title: "T", Artist: "A", Album: "B", AlbumArtist: "V"},
				Title:     "Angel", Artist: "Massive Attack", Album: "Mezzanine", AlbumArtist: "Various", Genre: "Trip Hop",
				Lyrics: "One\nTwo", Gain: audio.Gain{TrackGain: -7.10, TrackGainKnown: true}, Track: 300, Disc: 2, Year: 1998,
			},
		},
		"repeated":           {file: mp4Of(title, itemOf("\xa9nam", typeUTF8, "Second")), want: titled},
		"lowercase artist":   {file: mp4Of(itemOf("\xa9art", typeUTF8, "Massive Attack")), want: Tags{Artist: "Massive Attack"}},
		"numbered genre":     {file: mp4Of(itemOf("gnre", 0, "\x00\x12")), want: Tags{Genre: "Rock"}},
		"after an odd cover": {file: mp4Of(itemOf(coverItem, 99, "x"), title), want: titled},
		"after large audio":  {file: slices.Concat(fileType(), largeAudio, moovOf(title)), want: titled},
		"QuickTime":          {file: slices.Concat(fileType(), quickTime), want: titled},
		"items beside user data": {
			file: slices.Concat(fileType(), mp4test.Box("moov", mp4test.Box("udta", mp4test.Box(metaType, make([]byte, versionSize), mp4test.Box("ilst"))),
				mp4test.Box(metaType, make([]byte, versionSize), mp4test.Box("ilst", title)))),
			want: titled,
		},
		"second user data": {
			file: slices.Concat(fileType(), mp4test.Box("moov", mp4test.Box("udta", mp4test.Box("chpl")),
				mp4test.Box("udta", mp4test.Box(metaType, make([]byte, versionSize), mp4test.Box("ilst", title))))),
			want: titled,
		},
		"large item":      {file: mp4Of(itemOf("\xa9lyr", typeUTF8, string(make([]byte, maxText))), title), want: titled},
		"damaged item":    {file: mp4Of(title, []byte("\x00\x00\x00\x02\xa9ART")), want: titled},
		"no items":        {file: mp4Of(), want: Tags{}},
		"file type alone": {file: fileType(), want: Tags{}},
	}

	for name, tt := range tests {
		t.Run(name, func(t *testing.T) {
			t.Parallel()

			found, err := Read(t.Context(), bytes.NewReader(tt.file))
			require.NoError(t, err)
			assert.Equal(t, tt.want, found)
		})
	}
}

// TestMP4Cover covers the cover item of an MP4 file, whose first picture counts, whatever its type.
func TestMP4Cover(t *testing.T) {
	t.Parallel()

	for name, tt := range map[string]struct {
		file []byte
		want Picture
	}{
		"JPEG":    {file: mp4Of(itemOf(coverItem, typeJPEG, "jpeg")), want: Picture{MediaType: "image/jpeg", Data: []byte("jpeg")}},
		"BMP":     {file: mp4Of(itemOf(coverItem, typeBMP, "bmp")), want: Picture{MediaType: "image/bmp", Data: []byte("bmp")}},
		"no type": {file: mp4Of(itemOf(coverItem, 0, "jpeg")), want: Picture{MediaType: "", Data: []byte("jpeg")}},
		"several": {
			file: mp4Of(mp4test.Box(coverItem, valueOf(typePNG, "a"), valueOf(typeJPEG, "b")), itemOf(coverItem, typeJPEG, "c")),
			want: Picture{MediaType: "image/png", Data: []byte("a")},
		},
		"none": {file: mp4Of(itemOf("\xa9nam", typeUTF8, "x")), want: Picture{}},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()

			cover, err := Cover(t.Context(), bytes.NewReader(tt.file))
			require.NoError(t, err)
			assert.Equal(t, tt.want, cover)
		})
	}
}

// TestMP4Unreadable covers a read that fails at every offset of an MP4 file up to its last item. The tags and
// the cover fail with it.
func TestMP4Unreadable(t *testing.T) {
	t.Parallel()

	file := slices.Concat(fileType(), moovOf(itemOf("\xa9nam", typeUTF8, "x"), itemOf(coverItem, typePNG, "y")))

	for from := range file {
		t.Run(fmt.Sprintf("at %d", from), func(t *testing.T) {
			t.Parallel()

			_, err := Read(t.Context(), failingFile{Reader: bytes.NewReader(file), from: int64(from)})
			_, coverErr := Cover(t.Context(), failingFile{Reader: bytes.NewReader(file), from: int64(from)})

			require.ErrorIs(t, coverErr, errShare)

			if from < len(file)-len(itemOf(coverItem, typePNG, "y")) {
				require.ErrorIs(t, err, errShare)
			}
		})
	}
}

// TestMP4Fragments covers a file whose audio comes in fragments after its tags. None of them is read.
func TestMP4Fragments(t *testing.T) {
	t.Parallel()

	front := slices.Concat(
		mp4Of(itemOf("\xa9nam", typeUTF8, "x"), itemOf(coverItem, typePNG, "y")), mp4test.Box("mdat", make([]byte, header.SniffSize)),
	)
	file := failingFile{Reader: bytes.NewReader(append(front, mp4test.Box("moof", []byte("fragment"))...)), from: int64(len(front))}

	found, err := Read(t.Context(), file)
	require.NoError(t, err)
	assert.Equal(t, "x", found.Title)

	cover, err := Cover(t.Context(), file)
	require.NoError(t, err)
	assert.Equal(t, []byte("y"), cover.Data)
}

// TestMP4Crafted covers MP4 files whose boxes go deeper than any file's, or whose boxes are too many. The
// first would end the process if each box took stack.
func TestMP4Crafted(t *testing.T) {
	t.Parallel()

	const depth = 1 << 20

	nested := make([]byte, 0, depth*8)
	for level := range depth {
		nested = append(binary.BigEndian.AppendUint32(nested, uint32((depth-level)*8)), "moov"...)
	}

	title := moovOf(itemOf("\xa9nam", typeUTF8, "x"))

	for name, tt := range map[string]struct {
		file  []byte
		title string
	}{
		"nested":   {file: slices.Concat(fileType(), nested), title: ""},
		"flat":     {file: slices.Concat(fileType(), bytes.Repeat(mp4test.Box("free"), maxBoxes/2), title), title: "x"},
		"too many": {file: slices.Concat(fileType(), bytes.Repeat(mp4test.Box("free"), maxBoxes), title), title: ""},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()

			found, err := Read(t.Context(), bytes.NewReader(tt.file))
			require.NoError(t, err)
			assert.Equal(t, tt.title, found.Title)
		})
	}
}
