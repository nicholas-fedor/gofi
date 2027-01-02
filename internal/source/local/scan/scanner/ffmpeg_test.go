// Copyright (c) Nicholas Fedor 2027 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package scanner

import (
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/internal/audio"
	"github.com/nicholas-fedor/gofi/internal/audio/decode"
	"github.com/nicholas-fedor/gofi/internal/audio/ffmpeg"
	"github.com/nicholas-fedor/gofi/internal/audio/output"
	"github.com/nicholas-fedor/gofi/internal/source/local"
)

// TestScanFFmpegFormats covers an M4A file being skipped without ffmpeg. Once the scanner uses
// ffmpeg, the file is indexed with its length and with the codec its header names rather than
// the extension.
func TestScanFFmpegFormats(t *testing.T) {
	t.Parallel()

	db, _ := newLibrary(t)
	music := t.TempDir()

	raw, err := os.ReadFile(filepath.Join("..", "..", "..", "..", "audio", "testdata", "aac-44k.m4a"))
	require.NoError(t, err)
	require.NoError(t, os.WriteFile(filepath.Join(music, "tone.m4a"), raw, 0o600))

	res := scan(t, db, music)
	assert.Zero(t, res.Added, "without ffmpeg the file is skipped")
	assert.Zero(t, res.Failed)

	ff, err := ffmpeg.Find(t.Context(), output.DefaultSampleRate)
	if err != nil {
		t.Skip("ffmpeg is not installed")
	}

	scanner := New(db)
	scanner.UseFFmpeg(ff)

	res, err = scanner.Scan(t.Context(), []string{music})
	require.NoError(t, err)
	assert.Equal(t, 1, res.Added)

	tracks := indexedTracks(t, db)
	require.Len(t, tracks, 1)
	assert.Equal(t, "ffmpeg", tracks[0].Codec)
	assert.Equal(t, audio.Format{Codec: "AAC", BitDepth: 0, SampleRate: 44_100}, tracks[0].Format())
	assert.InDelta(t, (500 * time.Millisecond).Seconds(), tracks[0].Duration.Seconds(), 0.1)
}

// TestScanOggOpus covers an Opus file whose name says only that it is Ogg. It fails without ffmpeg, and
// is indexed with it.
func TestScanOggOpus(t *testing.T) {
	t.Parallel()

	db, music := newStore(t), t.TempDir()

	raw, err := os.ReadFile(filepath.Join("..", "..", "..", "..", "audio", "testdata", "opus-44k.opus"))
	require.NoError(t, err)
	require.NoError(t, os.WriteFile(filepath.Join(music, "tone.ogg"), raw, 0o600))

	res := scan(t, db, music)
	assert.Zero(t, res.Added)
	require.Len(t, res.Errors, 1)
	require.ErrorIs(t, res.Errors[0], decode.ErrNeedsFFmpeg)

	ff, err := ffmpeg.Find(t.Context(), output.DefaultSampleRate)
	if err != nil {
		t.Skip("ffmpeg is not installed")
	}

	scanner := New(db)
	scanner.UseFFmpeg(ff)

	res, err = scanner.Scan(t.Context(), []string{music})
	require.NoError(t, err)
	assert.Equal(t, 1, res.Added)

	tracks := indexedTracks(t, db)
	require.Len(t, tracks, 1)
	assert.Equal(t, "ffmpeg", tracks[0].Codec)
	assert.Equal(t, "OPUS", tracks[0].StreamCodec)
	assert.InDelta(t, (500 * time.Millisecond).Seconds(), tracks[0].Duration.Seconds(), 0.1)
}

// TestFFmpegLengthNeedsFFmpeg covers a file only ffmpeg reads when there is no ffmpeg.
func TestFFmpegLengthNeedsFFmpeg(t *testing.T) {
	t.Parallel()

	path := filepath.Join(t.TempDir(), "tone.m4a")
	require.NoError(t, os.WriteFile(path, []byte("x"), 0o600))

	file, err := os.Open(path)
	require.NoError(t, err)

	_, err = ffmpegLength(t.Context(), file, &local.Track{Path: path}, nil)
	require.ErrorIs(t, err, decode.ErrNeedsFFmpeg)
}
