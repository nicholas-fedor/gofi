// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package local

import (
	"testing"
	"time"

	"github.com/stretchr/testify/assert"

	"github.com/nicholas-fedor/gofi/internal/audio"
	"github.com/nicholas-fedor/gofi/internal/source"
)

// TestTrackAlbumRef covers the ref of the album a track is filed under, which the catalog's
// album listing gives that album. The ref is its album artist, or its own artist without one,
// then its album title. A track without an album title belongs to no album and has no ref.
func TestTrackAlbumRef(t *testing.T) {
	t.Parallel()

	// tests lists each indexed track and its album ref.
	tests := []struct {
		// name names the case.
		name string
		// track is the indexed track.
		track Track
		// want is the album ref.
		want string
	}{
		{
			name:  "album artist",
			track: Track{Artist: "Massive Attack feat. Elizabeth Fraser", AlbumArtist: "Massive Attack", Album: "Mezzanine"},
			want:  "Massive Attack\x1fMezzanine",
		},
		{
			name:  "track artist without an album artist",
			track: Track{Artist: "Björk", AlbumArtist: "", Album: "Homogenic"},
			want:  "Björk\x1fHomogenic",
		},
		{
			name:  "no artist at all",
			track: Track{Artist: "", AlbumArtist: "", Album: "Demos"},
			want:  "\x1fDemos",
		},
		{
			name:  "no album",
			track: Track{Artist: "Björk", AlbumArtist: "Björk", Album: ""},
			want:  "",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			assert.Equal(t, tt.want, tt.track.AlbumRef())
		})
	}
}

// TestTrackFormat covers the format a track shows. That is the codec its header names, such as
// ALAC in an M4A file, with the bit depth and sample rate. When the header named no codec, it is
// a name from its decoder or extension.
func TestTrackFormat(t *testing.T) {
	t.Parallel()

	// tests lists each indexed track and the format it shows.
	tests := []struct {
		// name names the case.
		name string
		// track is the indexed track.
		track Track
		// want is the format.
		want audio.Format
	}{
		{
			name:  "header codec",
			track: Track{Path: "/music/a.m4a", Codec: "ffmpeg", StreamCodec: "ALAC", BitDepth: 24, SampleRate: 96_000},
			want:  audio.Format{Codec: "ALAC", BitDepth: 24, SampleRate: 96_000},
		},
		{
			name:  "no bit depth",
			track: Track{Path: "/music/a.mp3", Codec: "mp3", StreamCodec: "MP3", SampleRate: 44_100},
			want:  audio.Format{Codec: "MP3", BitDepth: 0, SampleRate: 44_100},
		},
		{
			name:  "decoder name",
			track: Track{Path: "/music/a.flac", Codec: "flac"},
			want:  audio.Format{Codec: "FLAC", BitDepth: 0, SampleRate: 0},
		},
		{
			name:  "extension",
			track: Track{Path: "/music/a.wv", Codec: "ffmpeg"},
			want:  audio.Format{Codec: "WV", BitDepth: 0, SampleRate: 0},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			assert.Equal(t, tt.want, tt.track.Format())
		})
	}
}

// TestTrackItem covers the queue item of an indexed track, which plays its file from its path
// with its display metadata, the ref of its album, its format and its ReplayGain data.
func TestTrackItem(t *testing.T) {
	t.Parallel()

	track := Track{
		Path: "/music/Massive Attack/Mezzanine/01 Angel.flac", Title: "Angel", Artist: "Massive Attack",
		Album: "Mezzanine", Year: 1998, Duration: 6 * time.Minute, StreamCodec: "FLAC", BitDepth: 16,
		SampleRate: 44_100, Gain: audio.NewGain(new(-6.5), nil, nil, nil),
	}

	item := track.Item()
	assert.Equal(t, source.LocalKey, item.Source)
	assert.Equal(t, track.Path, item.Ref)
	assert.Equal(t, "Angel", item.Title)
	assert.Equal(t, "Massive Attack", item.Artist)
	assert.Equal(t, "Mezzanine", item.Album)
	assert.Equal(t, track.AlbumRef(), item.AlbumRef)
	assert.Equal(t, 1998, item.Year)
	assert.Equal(t, 6*time.Minute, item.Duration)
	assert.Equal(t, track.Format(), item.Format)
	assert.Equal(t, track.Gain, item.Gain)
}
