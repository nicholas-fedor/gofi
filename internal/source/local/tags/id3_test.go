// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package tags

import (
	"bytes"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/internal/audio"
	"github.com/nicholas-fedor/gofi/internal/audio/id3"
	"github.com/nicholas-fedor/gofi/internal/audio/id3/id3test"
	"github.com/nicholas-fedor/gofi/internal/catalog"
)

// id3Of returns a file that starts with an ID3v2.3 tag.
//
// Parameters:
//   - frames: the frames, each as its ID and then its content.
//
// Returns:
//   - []byte: the file.
func id3Of(frames ...[2]string) []byte {
	stored := make([][]byte, 0, len(frames))

	for _, frame := range frames {
		stored = append(stored, id3test.Frame(3, frame[0], 0, frame[1]))
	}

	return append(id3test.Tag(3, 0, stored...), "audio"...)
}

// TestID3Tags covers the tags of an ID3v2 tag. Of frames with the same ID, the first one with text counts.
func TestID3Tags(t *testing.T) {
	t.Parallel()

	tests := map[string]struct {
		file []byte
		want Tags
	}{
		"every tag": {
			file: id3Of(
				[2]string{"TIT2", "\x00Angel"}, [2]string{"TPE1", "\x00Massive Attack"}, [2]string{"TALB", "\x00Mezzanine"},
				[2]string{"TPE2", "\x00Various"}, [2]string{"TCON", "\x00(27)"}, [2]string{"USLT", "\x00eng\x00One\nTwo"},
				[2]string{"TRCK", "\x001/11"}, [2]string{"TPOS", "\x002/2"}, [2]string{"TYER", "\x001998"},
				[2]string{"TSOT", "\x00Angel "}, [2]string{"TSOP", "\x00Attack, Massive"}, [2]string{"TSOA", "\x00Mezz"},
				[2]string{"TSO2", "\x00Var"}, [2]string{"TXXX", "\x00REPLAYGAIN_TRACK_GAIN\x00-7.10 dB"},
				[2]string{"TXXX", "\x00other\x00x"}, [2]string{"COMM", "\x00engreplaygain_track_peak\x000.5"},
			),
			want: Tags{
				SortNames: catalog.SortNames{Title: "Angel", Artist: "Attack, Massive", Album: "Mezz", AlbumArtist: "Var"},
				Title:     "Angel", Artist: "Massive Attack", Album: "Mezzanine", AlbumArtist: "Various", Genre: "Trip-Hop",
				Lyrics: "One\nTwo", Gain: audio.Gain{TrackGain: -7.10, TrackGainKnown: true}, Track: 1, Disc: 2, Year: 1998,
			},
		},
		"repeated": {
			file: id3Of([2]string{"TIT2", "\x00 "}, [2]string{"TIT2", "\x00First"}, [2]string{"TIT2", "\x00Second"}),
			want: Tags{Title: "First"},
		},
		"month":      {file: id3Of([2]string{"TDRC", "\x002004-05"}, [2]string{"TYER", "\x001998"}), want: Tags{Year: 2004}},
		"timestamp":  {file: id3Of([2]string{"TDRC", "\x002004-05-06T10:00:00"}), want: Tags{Year: 2004}},
		"large":      {file: id3Of([2]string{"TPE1", string(make([]byte, maxText+1))}, [2]string{"TIT2", "\x00Kept"}), want: Tags{Title: "Kept"}},
		"without":    {file: id3Of(), want: Tags{}},
		"cut inside": {file: id3Of([2]string{"TIT2", "\x00Kept"}, [2]string{"TPE1", "\x00Lost"})[:38], want: Tags{Title: "Kept"}},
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

// id3v1Of returns an ID3v1 tag with a title.
//
// Parameters:
//   - title: the title.
//
// Returns:
//   - []byte: the tag.
func id3v1Of(title string) []byte {
	tag := make([]byte, id3.V1Size)
	copy(tag, "TAG"+title)

	return tag
}

// TestID3Cover covers the pictures of an ID3v2 tag. A front cover counts before the picture in front of
// it.
func TestID3Cover(t *testing.T) {
	t.Parallel()

	back := [2]string{"APIC", "\x00image/jpeg\x00\x04\x00back"}
	front := [2]string{"APIC", "\x00IMAGE/PNG\x00\x03\x00front"}

	for name, tt := range map[string]struct {
		file []byte
		want Picture
	}{
		"front after another": {file: id3Of(back, front, back), want: Picture{MediaType: "image/png", Data: []byte("front")}},
		"no front":            {file: id3Of(back), want: Picture{MediaType: "image/jpeg", Data: []byte("back")}},
		"damaged":             {file: id3Of([2]string{"APIC", "\x00image/jpeg"}), want: Picture{}},
		"none":                {file: id3Of([2]string{"TIT2", "\x00x"}), want: Picture{}},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()

			cover, err := Cover(t.Context(), bytes.NewReader(tt.file))
			require.NoError(t, err)
			assert.Equal(t, tt.want, cover)
		})
	}
}

// TestID3v1Tags covers the ID3v1 tag at the end of a file, and a file of its size without one.
func TestID3v1Tags(t *testing.T) {
	t.Parallel()

	tag := id3v1Of("Title")
	copy(tag[33:], "Artist")
	copy(tag[63:], "Album")
	copy(tag[93:], "1997")
	tag[126], tag[127] = 4, 17

	found, err := Read(t.Context(), bytes.NewReader(append(make([]byte, 100), tag...)))
	require.NoError(t, err)
	assert.Equal(t, Tags{Title: "Title", Artist: "Artist", Album: "Album", Genre: "Rock", Track: 4, Year: 1997}, found)

	found, err = Read(t.Context(), bytes.NewReader(make([]byte, 300)))
	require.NoError(t, err)
	assert.Equal(t, Tags{}, found)
}

// TestID3v1Fallback covers a file whose ID3v2 header is malformed, which has its tags from its end.
func TestID3v1Fallback(t *testing.T) {
	t.Parallel()

	tag := id3v1Of("Title")

	found, err := Read(t.Context(), bytes.NewReader(append([]byte("ID3\x03\x00\x00\xff\xff\xff\xff"), tag...)))
	require.NoError(t, err)
	assert.Equal(t, "Title", found.Title)
}

// TestID3Crafted covers ID3v2 tags that repeat a frame or a genre many times. They read in time that grows with
// their size alone.
func TestID3Crafted(t *testing.T) {
	t.Parallel()

	for name, file := range map[string][]byte{
		"frames": id3Of(slices.Repeat([][2]string{{"TIT2", "\x00"}}, 100_000)...),
		"genres": id3Of([2]string{"TCON", "\x00" + strings.Repeat("(0)", 300_000)}),
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()

			start := time.Now()

			_, err := Read(t.Context(), bytes.NewReader(file))
			require.NoError(t, err)
			assert.Less(t, time.Since(start), 10*time.Second)
		})
	}
}
