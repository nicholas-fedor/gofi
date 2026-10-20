// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package local

import (
	"context"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/internal/audio"
	"github.com/nicholas-fedor/gofi/internal/audio/header"
	"github.com/nicholas-fedor/gofi/internal/playback"
	"github.com/nicholas-fedor/gofi/internal/sources"
)

// TestLeadingNumber covers leadingNumber on track and disc tag values, including
// "n/total" forms, padding, negative numbers, and non-string values.
func TestLeadingNumber(t *testing.T) {
	t.Parallel()

	// tests maps each raw tag value to the number leadingNumber should return.
	tests := map[any]int{
		"3":       3,
		"3/11":    3,
		" 07 / 9": 7,
		"/11":     0,
		"x":       0,
		"-2":      0,
		5:         0,
		nil:       0,
	}

	for raw, want := range tests {
		assert.Equal(t, want, leadingNumber(raw), "%v", raw)
	}
}

// TestTrackAlbumRef covers the ref of the album a track is filed under, which the catalog's
// album listing gives that album: its album artist, or its own artist without one, then its
// album title, and no ref for a track without an album title, which belongs to no album.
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

// TestTrackFormat covers the format a track shows: the codec its header names, such as ALAC in
// an M4A file, with the bit depth and sample rate, and a name from its decoder or extension when
// the header named no codec.
func TestTrackFormat(t *testing.T) {
	t.Parallel()

	// tests lists each indexed track and the format it shows.
	tests := []struct {
		// name names the case.
		name string
		// track is the indexed track.
		track Track
		// want is the format.
		want playback.Format
	}{
		{
			name:  "header codec",
			track: Track{Path: "/music/a.m4a", Codec: "ffmpeg", StreamCodec: "ALAC", BitDepth: 24, SampleRate: 96_000},
			want:  playback.Format{Codec: "ALAC", BitDepth: 24, SampleRate: 96_000},
		},
		{
			name:  "no bit depth",
			track: Track{Path: "/music/a.mp3", Codec: "mp3", StreamCodec: "MP3", SampleRate: 44_100},
			want:  playback.Format{Codec: "MP3", BitDepth: 0, SampleRate: 44_100},
		},
		{
			name:  "decoder name",
			track: Track{Path: "/music/a.flac", Codec: "flac"},
			want:  playback.Format{Codec: "FLAC", BitDepth: 0, SampleRate: 0},
		},
		{
			name:  "extension",
			track: Track{Path: "/music/a.wv", Codec: "ffmpeg"},
			want:  playback.Format{Codec: "WV", BitDepth: 0, SampleRate: 0},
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
		SampleRate: 44_100, Gain: playback.NewGain(new(-6.5), nil, nil, nil),
	}

	item := track.Item()
	assert.Equal(t, sources.LocalKey, item.Source)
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

// TestProbe covers reading a file's format for the scanner: a header it recognizes, a file that
// is not audio, which has no format and is no error, and the failures that are errors because
// the file may read on a later scan: a canceled scan and a read failure.
func TestProbe(t *testing.T) {
	t.Parallel()

	open := func(t *testing.T, path string) *os.File {
		t.Helper()

		file, err := os.Open(path)
		require.NoError(t, err)
		t.Cleanup(func() { _ = file.Close() })

		return file
	}

	music := filepath.Join("testdata", "music")
	angel := filepath.Join(music, "Massive Attack", "Mezzanine", "01 Angel.flac")

	format, err := probe(t.Context(), open(t, angel))
	require.NoError(t, err)
	assert.Equal(t, header.Info{Codec: "FLAC", BitDepth: 16, SampleRate: 44_100, InputRate: 0, Samples: 11_025}, format)

	format, err = probe(t.Context(), open(t, filepath.Join(music, "Loose", "notes.txt")))
	require.NoError(t, err)
	assert.Equal(t, header.Info{}, format)

	ctx, cancel := context.WithCancel(t.Context())
	cancel()

	_, err = probe(ctx, open(t, angel))
	require.ErrorIs(t, err, context.Canceled)

	closed := open(t, angel)
	require.NoError(t, closed.Close())

	_, err = probe(t.Context(), closed)
	require.ErrorIs(t, err, os.ErrClosed)
}

// TestReadFailures covers the reads that fail a file: a file that vanished before it was
// opened, and one whose header cannot be read, which closes the file.
func TestReadFailures(t *testing.T) {
	t.Parallel()

	root := t.TempDir()

	dir, err := os.OpenRoot(root)
	require.NoError(t, err)

	defer dir.Close()

	missing := job{rel: "gone.flac", path: filepath.Join(root, "gone.flac"), existed: true, refresh: refresh{header: true}}

	_, err = readFile(t.Context(), dir, missing, nil)
	require.ErrorIs(t, err, os.ErrNotExist)

	_, err = refreshFile(t.Context(), dir, missing)
	require.ErrorIs(t, err, os.ErrNotExist)

	path := filepath.Join("testdata", "music", "Massive Attack", "Mezzanine", "01 Angel.flac")

	file, err := os.Open(path)
	require.NoError(t, err)

	info, err := file.Stat()
	require.NoError(t, err)
	require.NoError(t, file.Close())

	_, err = readTrack(t.Context(), file, path, info, nil)
	require.ErrorIs(t, err, os.ErrClosed)
}

// TestHeaderLength covers the lengths a stream header gives: a FLAC and an MP3 header that count
// their samples, a stream too long for nanoseconds in one product, and no length from a header
// without a count, without a rate, of another codec than the file's name says, or of a codec
// whose header is not trusted for it.
func TestHeaderLength(t *testing.T) {
	t.Parallel()

	for name, tc := range map[string]struct {
		codec  audio.Codec
		format header.Info
		want   time.Duration
		ok     bool
	}{
		"flac": {
			codec: audio.CodecFLAC, format: header.Info{Codec: "FLAC", SampleRate: 44_100, Samples: 66_150},
			want: 1500 * time.Millisecond, ok: true,
		},
		"mp3": {
			codec: audio.CodecMP3, format: header.Info{Codec: "MP3", SampleRate: 22_050, Samples: 22 * 576},
			want: 574_693_877 * time.Nanosecond, ok: true,
		},
		"long": {
			codec: audio.CodecFLAC, format: header.Info{Codec: "FLAC", SampleRate: 192_000, Samples: 1 << 35},
			want: 178_956*time.Second + 970_666_666*time.Nanosecond, ok: true,
		},
		"no count":    {codec: audio.CodecFLAC, format: header.Info{Codec: "FLAC", SampleRate: 44_100}},
		"no rate":     {codec: audio.CodecMP3, format: header.Info{Codec: "MP3", Samples: 1}},
		"other codec": {codec: audio.CodecMP3, format: header.Info{Codec: "FLAC", SampleRate: 44_100, Samples: 1}},
		"wav":         {codec: audio.CodecWAV, format: header.Info{Codec: "WAV", SampleRate: 44_100, Samples: 1}},
	} {
		got, ok := headerLength(tc.codec, tc.format)
		assert.Equal(t, tc.ok, ok, name)
		assert.Equal(t, tc.want, got, name)
	}
}
