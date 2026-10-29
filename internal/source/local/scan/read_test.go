// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package scan

import (
	"context"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/internal/audio/header"
	"github.com/nicholas-fedor/gofi/internal/media"
)

// TestLeadingNumber covers reading the number before an optional "/total" in track and disc
// tag values. It covers "n/total" forms, padding, negative numbers, and non-string values.
func TestLeadingNumber(t *testing.T) {
	t.Parallel()

	// tests maps each raw tag value to the number read from it.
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

// TestProbe covers reading a file's format for the scanner:
//   - a header it recognizes.
//   - a file that is not audio, which has no format and is no error.
//   - the failures that are errors because the file may read on a later scan: a canceled scan
//     and a read failure.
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

// TestHeaderLength covers the lengths a stream header gives:
//   - a FLAC and an MP3 header that count their samples.
//   - a stream too long for nanoseconds in one product.
//   - no length from a header without a count, without a rate, of another codec than the file's
//     name says, or of a codec whose header is not trusted for it.
func TestHeaderLength(t *testing.T) {
	t.Parallel()

	for name, tc := range map[string]struct {
		codec  media.Codec
		format header.Info
		want   time.Duration
		ok     bool
	}{
		"flac": {
			codec: media.CodecFLAC, format: header.Info{Codec: "FLAC", SampleRate: 44_100, Samples: 66_150},
			want: 1500 * time.Millisecond, ok: true,
		},
		"mp3": {
			codec: media.CodecMP3, format: header.Info{Codec: "MP3", SampleRate: 22_050, Samples: 22 * 576},
			want: 574_693_877 * time.Nanosecond, ok: true,
		},
		"long": {
			codec: media.CodecFLAC, format: header.Info{Codec: "FLAC", SampleRate: 192_000, Samples: 1 << 35},
			want: 178_956*time.Second + 970_666_666*time.Nanosecond, ok: true,
		},
		"no count":    {codec: media.CodecFLAC, format: header.Info{Codec: "FLAC", SampleRate: 44_100}},
		"no rate":     {codec: media.CodecMP3, format: header.Info{Codec: "MP3", Samples: 1}},
		"other codec": {codec: media.CodecMP3, format: header.Info{Codec: "FLAC", SampleRate: 44_100, Samples: 1}},
		"wav":         {codec: media.CodecWAV, format: header.Info{Codec: "WAV", SampleRate: 44_100, Samples: 1}},
	} {
		got, ok := headerLength(tc.codec, tc.format)
		assert.Equal(t, tc.ok, ok, name)
		assert.Equal(t, tc.want, got, name)
	}
}
