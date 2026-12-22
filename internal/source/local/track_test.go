// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package local

import (
	"testing"
	"time"

	"github.com/stretchr/testify/assert"

	"github.com/nicholas-fedor/gofi/internal/audio"
	"github.com/nicholas-fedor/gofi/internal/catalog"
	"github.com/nicholas-fedor/gofi/internal/source"
)

// TestTrackAlbumRef covers the ref of the album a track is filed under.
//
// The catalog's album listing gives it that album. The ref is made of its album artist and its
// album title, with its own artist in place of a missing album artist. A track without an album
// title belongs to no album and has no ref.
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

// TestTrackArtistRef covers the ref of the artist a track's album is filed under. That is its album
// artist, or the artist its folder gives, or its own artist, or none.
func TestTrackArtistRef(t *testing.T) {
	t.Parallel()

	assert.Equal(t, "Massive Attack",
		(&Track{Artist: "Massive Attack feat. Elizabeth Fraser", AlbumArtist: "Massive Attack"}).ArtistRef())
	assert.Equal(t, "Massive Attack",
		(&Track{Artist: "Tricky", AlbumArtist: "Massive Attack", FiledArtist: "Various Artists"}).ArtistRef())
	assert.Equal(t, "Various Artists", (&Track{Artist: "The Kinks", FiledArtist: "Various Artists"}).ArtistRef())
	assert.Equal(t, "Björk", (&Track{Artist: "Björk"}).ArtistRef())
	assert.Empty(t, (&Track{}).ArtistRef())
}

// TestSplitAlbumRef covers splitting an album ref into its artist and its title. A ref that
// AlbumRef joined splits back into the same two, even with an empty artist. A ref that lacks a
// separator or a title is no album's ref and does not split.
func TestSplitAlbumRef(t *testing.T) {
	t.Parallel()

	// tests lists each ref and the artist and title it splits into.
	tests := []struct {
		// name names the case.
		name string
		// ref is the album ref.
		ref string
		// artist is the artist it should give.
		artist string
		// title is the title it should give.
		title string
		// ok says whether it should split.
		ok bool
	}{
		{name: "artist and title", ref: AlbumRef("Massive Attack", "Mezzanine"), artist: "Massive Attack", title: "Mezzanine", ok: true},
		{name: "no artist", ref: AlbumRef("", "Demos"), artist: "", title: "Demos", ok: true},
		{name: "no separator", ref: "Mezzanine", artist: "", title: "", ok: false},
		{name: "empty", ref: "", artist: "", title: "", ok: false},
		{name: "no title", ref: AlbumRef("Massive Attack", ""), artist: "", title: "", ok: false},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			artist, title, ok := SplitAlbumRef(tt.ref)
			assert.Equal(t, tt.artist, artist)
			assert.Equal(t, tt.title, title)
			assert.Equal(t, tt.ok, ok)
		})
	}
}

// TestTrackFormat covers the format a track shows. That is the codec its header names, such as ALAC
// in an M4A file, with the bit depth and sample rate. When the header's codec was not recognized,
// it is a name from its decoder or extension.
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

// TestTrackAsTrack covers the track an indexed file plays as, with all its metadata.
func TestTrackAsTrack(t *testing.T) {
	t.Parallel()

	track := Track{
		Path: "/music/Massive Attack/Mezzanine/01 Angel.flac", Title: "Angel", Artist: "Massive Attack",
		AlbumArtist: "Massive Attack", Album: "Mezzanine", Genre: "Trip hop", Year: 1998, DiscNo: 2,
		TrackNo: 1, Duration: 6 * time.Minute, StreamCodec: "FLAC", BitDepth: 16, SampleRate: 44_100,
		Gain: audio.NewGain(new(-6.5), nil, nil, nil),
	}

	assert.Equal(t, catalog.Track{
		Source: source.LocalKey, Ref: track.Path, Title: "Angel", Artist: "Massive Attack",
		ArtistRef: "Massive Attack", Album: "Mezzanine", AlbumRef: track.AlbumRef(), Genre: "Trip hop",
		Format: track.Format(), Gain: track.Gain, Year: 1998, Disc: 2, Number: 1, Duration: 6 * time.Minute,
	}, track.AsTrack())
}

// TestCodecName covers naming a track's codec in upper case when its header named none. It also
// covers naming the files that ffmpeg decodes, or whose codec is unknown, by their extensions,
// since their decoder's name says nothing about the file.
func TestCodecName(t *testing.T) {
	t.Parallel()

	// tests lists each indexed codec and path, and the name it should give.
	tests := []struct {
		// name names the case.
		name string
		// codec is the codec in the index.
		codec string
		// path is the file path.
		path string
		// want is the name.
		want string
	}{
		{name: "decoded codec", codec: "vorbis", path: "/music/a.ogg", want: "VORBIS"},
		{name: "ffmpeg file", codec: "ffmpeg", path: "/music/a.m4a", want: "M4A"},
		{name: "unknown codec", codec: "unknown", path: "/music/a.Opus", want: "OPUS"},
		{name: "no extension", codec: "ffmpeg", path: "/music/a", want: ""},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			assert.Equal(t, tt.want, codecName(&Track{Codec: tt.codec, Path: tt.path}))
		})
	}
}
