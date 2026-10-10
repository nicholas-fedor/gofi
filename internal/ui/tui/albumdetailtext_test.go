// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package tui

import (
	"testing"
	"time"

	"github.com/stretchr/testify/assert"

	"github.com/nicholas-fedor/gofi/internal/playback"
	"github.com/nicholas-fedor/gofi/internal/sources"
	"github.com/nicholas-fedor/gofi/internal/sources/local"
	tuimocks "github.com/nicholas-fedor/gofi/internal/ui/tui/mocks"
)

// TestDetailText covers the meta row and the footer for albums whose source reports some, all or
// none of the year, the track count and the length.
func TestDetailText(t *testing.T) {
	t.Parallel()

	// short is a track shorter than a minute, whose length rounds up to one minute.
	short := sources.Track{
		Source: local.Name, Ref: "single/1", Title: "Intro", Artist: "", Album: "", Year: 0, Duration: 45 * time.Second,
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
		{"unknown while loading", sources.Album{Source: local.Name, Ref: "x", Title: "X"}, nil, "", "", false},
		{
			"summed once loaded",
			sources.Album{Source: local.Name, Ref: "x", Title: "X", Year: 12},
			[]sources.Track{short},
			"1 track  ·  1 min", "1 track · 0:45", true,
		},
		{
			"empty album",
			sources.Album{Source: local.Name, Ref: "x", Title: "X", Year: 2001},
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

	tests := []struct {
		name   string
		tracks []sources.Track
		want   []string
	}{
		{"one disc", []sources.Track{track(1, 1), track(1, 2), track(1, 12)}, []string{"1", "2", "12"}},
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
		for _, format := range formats {
			tracks = append(tracks, sources.Track{Format: format})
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
	assert.Equal(t, "FLAC · 16-bit · 44.1 kHz", formatText(sharedFormat(album(vbr, flac))))
}
