// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package albumdetail

import (
	"testing"
	"time"

	"github.com/stretchr/testify/assert"

	"github.com/nicholas-fedor/gofi/internal/playback"
	"github.com/nicholas-fedor/gofi/internal/sources"
	"github.com/nicholas-fedor/gofi/internal/ui/format"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/designtest"
)

// TestText covers the meta row and the footer for albums whose source reports some, all or
// none of the year, the track count and the length.
func TestText(t *testing.T) {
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
		{"board", designtest.DetailAlbum(), designtest.DetailTracks(), "1998  ·  Trip hop  ·  11 tracks  ·  63 min", "11 tracks · 63:23", true},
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

			list := List{Tracks: tt.tracks, Loaded: tt.loaded}

			assert.Equal(t, tt.meta, meta(&tt.album, &list))
			assert.Equal(t, tt.footer, footer(&tt.album, &list))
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

	assert.Equal(t, flac, SharedFormat(album(flac, flac)))
	assert.Equal(t, playback.Format{Codec: "FLAC"}, SharedFormat(album(flac, hires)))
	assert.Equal(t, playback.Format{SampleRate: 44100}, SharedFormat(album(flac, mp3)))
	assert.Equal(t, playback.Format{}, SharedFormat(nil))

	cbr := playback.Format{Codec: "MP3", BitDepth: 0, SampleRate: 44100, Bitrate: 320}
	vbr := playback.Format{Codec: "FLAC", BitDepth: 16, SampleRate: 44100, Bitrate: 1011}
	assert.Equal(t, mp3, SharedFormat(album(cbr, cbr)), "the album line names no bitrate")
	assert.Equal(t, flac, SharedFormat(album(vbr)), "a single track's bitrate is left out too")
	assert.Equal(t, "FLAC · 16-bit · 44.1 kHz", format.Encoding(SharedFormat(album(vbr, flac))))
}

// TestTotals covers an album's own count until its tracks load, then the loaded count, and its own
// length, or the sum of its tracks' lengths when the source reports none.
func TestTotals(t *testing.T) {
	t.Parallel()

	album := designtest.DetailAlbum()
	list := List{}

	count, length := Totals(&album, &list)
	assert.Equal(t, 11, count)
	assert.Equal(t, designtest.MinSec(63, 23), length)

	album.Tracks, album.Duration = 0, 0

	count, _ = Totals(&album, &list)
	assert.Equal(t, -1, count, "the count stays unknown until the tracks load")

	list = List{Tracks: designtest.DetailTracks()[:2], Loaded: true}

	count, length = Totals(&album, &list)
	assert.Equal(t, 2, count)
	assert.Equal(t, designtest.MinSec(11, 16), length)
}
