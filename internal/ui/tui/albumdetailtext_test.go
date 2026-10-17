// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package tui

import (
	"fmt"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"

	"github.com/nicholas-fedor/gofi/internal/playback"
	"github.com/nicholas-fedor/gofi/internal/sources"
	"github.com/nicholas-fedor/gofi/internal/ui/format"
	tuimocks "github.com/nicholas-fedor/gofi/internal/ui/tui/mocks"
)

// TestDetailText covers the meta row and the footer for albums whose source reports some, all or
// none of the year, the track count and the length.
func TestDetailText(t *testing.T) {
	t.Parallel()

	// short is a track shorter than a minute, whose length rounds up to one minute.
	short := sources.Track{
		Source: sources.LocalKey, Ref: "single/1", Title: "Intro", Artist: "", Album: "", Year: 0, Duration: 45 * time.Second,
	}

	// tests lists each album, its tracks once loaded, and the text it shows.
	tests := []struct {
		name   string
		album  sources.Album
		tracks []sources.Track
		meta   string
		footer string
		loaded bool
	}{
		{"board", detailAlbum(), detailTracks(), "1998  ·  Trip hop  ·  11 tracks  ·  63 min", "11 tracks · 63:23", true},
		{"unknown while loading", sources.Album{Source: sources.LocalKey, Ref: "x", Title: "X"}, nil, "", "", false},
		{
			"summed once loaded",
			sources.Album{Source: sources.LocalKey, Ref: "x", Title: "X", Year: 12},
			[]sources.Track{short},
			"1 track  ·  1 min", "1 track · 0:45", true,
		},
		{
			"empty album",
			sources.Album{Source: sources.LocalKey, Ref: "x", Title: "X", Year: 2001},
			nil,
			"2001  ·  0 tracks", "0 tracks", true,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			s := newAlbumDetail(&tt.album, tuimocks.NewMockControls(t), testCall(t))
			s.tracks, s.loaded = tt.tracks, tt.loaded

			assert.Equal(t, tt.meta, detailMeta(s))
			assert.Equal(t, tt.footer, detailFooter(s))
		})
	}
}

// TestDetailNumbers covers the numbers of the track table: each track's number on its disc,
// the disc before it on an album of several discs, and the position for a track whose number is
// not known.
func TestDetailNumbers(t *testing.T) {
	t.Parallel()

	// track builds a track on a disc with a number.
	track := func(disc, number int) sources.Track {
		return sources.Track{Disc: disc, Number: number}
	}

	// discs builds an album of discs holding counts tracks each, numbered from 1 on each disc.
	discs := func(counts ...int) []sources.Track {
		var tracks []sources.Track

		for disc, count := range counts {
			for number := 1; number <= count; number++ {
				tracks = append(tracks, track(disc+1, number))
			}
		}

		return tracks
	}

	// numbered lists the numbers of an album of discs holding counts tracks each, each padded
	// to digits.
	numbered := func(digits int, counts ...int) []string {
		var numbers []string

		for disc, count := range counts {
			for number := 1; number <= count; number++ {
				numbers = append(numbers, fmt.Sprintf("%d-%0*d", disc+1, digits, number))
			}
		}

		return numbers
	}

	// tests lists albums at the edges of the padding: discs of 9, 10 and 12 tracks, and single
	// discs, which are never padded.
	tests := []struct {
		name   string
		tracks []sources.Track
		want   []string
	}{
		{"one disc", []sources.Track{track(1, 1), track(1, 2), track(1, 12)}, []string{"1", "2", "12"}},
		{"one disc of ten", discs(10), []string{"1", "2", "3", "4", "5", "6", "7", "8", "9", "10"}},
		{"discs of nine", discs(9, 3), numbered(1, 9, 3)},
		{"a disc of ten", discs(10, 2), numbered(2, 10, 2)},
		{"a second disc of ten", discs(3, 10), numbered(2, 3, 10)},
		{"a disc of twelve", discs(12, 11), numbered(2, 12, 11)},
		{"no disc", []sources.Track{track(0, 3), track(0, 4)}, []string{"3", "4"}},
		{"two discs", []sources.Track{track(1, 9), track(2, 1), track(0, 2)}, []string{"1-9", "2-1", "1-2"}},
		{"unknown numbers", []sources.Track{track(0, 0), track(1, 0)}, []string{"1", "2"}},
		{"no tracks", nil, []string{}},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			assert.Equal(t, tt.want, detailNumbers(tt.tracks))
		})
	}
}

// TestSharedFormat covers the format of an album: what every track shares, with each field the
// tracks differ in left unknown, and the bitrate always left out, even one every track shares.
func TestSharedFormat(t *testing.T) {
	t.Parallel()

	flac := playback.Format{Codec: "FLAC", BitDepth: 16, SampleRate: 44100}
	hires := playback.Format{Codec: "FLAC", BitDepth: 24, SampleRate: 96000}
	mp3 := playback.Format{Codec: "MP3", BitDepth: 0, SampleRate: 44100}

	// album builds the tracks of an album in the formats.
	album := func(formats ...playback.Format) []sources.Track {
		tracks := make([]sources.Track, 0, len(formats))
		for _, encoding := range formats {
			tracks = append(tracks, sources.Track{Format: encoding})
		}

		return tracks
	}

	assert.Equal(t, flac, sharedFormat(album(flac, flac)))
	assert.Equal(t, playback.Format{Codec: "FLAC"}, sharedFormat(album(flac, hires)))
	assert.Equal(t, playback.Format{SampleRate: 44100}, sharedFormat(album(flac, mp3)))
	assert.Equal(t, playback.Format{}, sharedFormat(nil))

	cbr := playback.Format{Codec: "MP3", BitDepth: 0, SampleRate: 44100, Bitrate: 320}
	vbr := playback.Format{Codec: "FLAC", BitDepth: 16, SampleRate: 44100, Bitrate: 1011}
	assert.Equal(t, mp3, sharedFormat(album(cbr, cbr)), "the album line names no bitrate")
	assert.Equal(t, flac, sharedFormat(album(vbr)), "a single track's bitrate is left out too")
	assert.Equal(t, "FLAC · 16-bit · 44.1 kHz", format.Encoding(sharedFormat(album(vbr, flac))))
}
