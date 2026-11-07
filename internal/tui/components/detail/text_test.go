// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package detail

import (
	"testing"

	"github.com/stretchr/testify/assert"

	"github.com/nicholas-fedor/gofi/internal/audio"
	"github.com/nicholas-fedor/gofi/internal/catalog"
	"github.com/nicholas-fedor/gofi/internal/tui/components/caption"
	"github.com/nicholas-fedor/gofi/internal/tui/designtest"
	"github.com/nicholas-fedor/gofi/internal/tui/designtest/library"
)

// TestSharedFormat covers the format of an album. It holds what every track shares, with each
// field the tracks differ in left unknown. The bitrate is always left out, even one every track
// shares.
func TestSharedFormat(t *testing.T) {
	t.Parallel()

	flac := audio.Format{Codec: "FLAC", BitDepth: 16, SampleRate: 44100}
	hires := audio.Format{Codec: "FLAC", BitDepth: 24, SampleRate: 96000}
	mp3 := audio.Format{Codec: "MP3", BitDepth: 0, SampleRate: 44100}

	// album builds the tracks of an album in the formats.
	album := func(formats ...audio.Format) []catalog.Track {
		tracks := make([]catalog.Track, 0, len(formats))
		for _, encoding := range formats {
			tracks = append(tracks, catalog.Track{Format: encoding})
		}

		return tracks
	}

	assert.Equal(t, flac, SharedFormat(album(flac, flac)))
	assert.Equal(t, audio.Format{Codec: "FLAC"}, SharedFormat(album(flac, hires)))
	assert.Equal(t, audio.Format{SampleRate: 44100}, SharedFormat(album(flac, mp3)))
	assert.Equal(t, audio.Format{}, SharedFormat(nil))

	cbr := audio.Format{Codec: "MP3", BitDepth: 0, SampleRate: 44100, Bitrate: 320}
	vbr := audio.Format{Codec: "FLAC", BitDepth: 16, SampleRate: 44100, Bitrate: 1011}
	assert.Equal(t, mp3, SharedFormat(album(cbr, cbr)), "the album line names no bitrate")
	assert.Equal(t, flac, SharedFormat(album(vbr)), "a single track's bitrate is left out too")
	assert.Equal(t, "FLAC · 16-bit · 44.1 kHz", caption.Encoding(SharedFormat(album(vbr, flac))))
}

// TestTotals covers these totals:
//   - an album's own count until its tracks load, then the loaded count.
//   - its own length, or the sum of its tracks' lengths when the source reports none.
func TestTotals(t *testing.T) {
	t.Parallel()

	album := library.DetailAlbum()
	list := List{}

	count, length := Totals(&album, &list)
	assert.Equal(t, 11, count)
	assert.Equal(t, designtest.MinSec(63, 23), length)

	album.Tracks, album.Duration = 0, 0

	count, _ = Totals(&album, &list)
	assert.Equal(t, -1, count, "the count stays unknown until the tracks load")

	list = List{Tracks: library.DetailTracks()[:2], Loaded: true}

	count, length = Totals(&album, &list)
	assert.Equal(t, 2, count)
	assert.Equal(t, designtest.MinSec(11, 16), length)
}
