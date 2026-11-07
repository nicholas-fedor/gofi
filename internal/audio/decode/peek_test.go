// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package decode

import (
	"bytes"
	"errors"
	"io"
	"os"
	"path/filepath"
	"testing"
	"testing/iotest"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/internal/audio"
)

// errOggDown is the failure of a stream that drops while its codec is read.
var errOggDown = errors.New("connection reset")

// TestOggCodecBodies covers naming the codec of an Ogg body and reading it from its start again.
// A file seeks back. A stream gets the bytes it lost put back. A failed read is an error.
func TestOggCodecBodies(t *testing.T) {
	t.Parallel()

	path := filepath.Join("..", "testdata", "opus-44k.opus")

	data, err := os.ReadFile(path)
	require.NoError(t, err)
	require.FileExists(t, path)

	file, err := os.Open(path)
	require.NoError(t, err)

	body, codec, err := oggCodec(file)
	require.NoError(t, err)
	assert.Equal(t, audio.CodecOpus, codec)

	got, err := io.ReadAll(body)
	require.NoError(t, err)
	require.NoError(t, body.Close())
	assert.Equal(t, data, got, "the file reads from its start")

	body, codec, err = oggCodec(io.NopCloser(bytes.NewReader(data)))
	require.NoError(t, err)
	assert.Equal(t, audio.CodecOpus, codec)

	got, err = io.ReadAll(body)
	require.NoError(t, err)
	assert.Equal(t, data, got, "the stream reads from its start")

	_, _, err = oggCodec(io.NopCloser(iotest.ErrReader(errOggDown)))
	require.ErrorIs(t, err, errOggDown)
}

// TestOggCodecNames covers naming the codec in an Ogg body's first page: Opus and FLAC by their
// magic. It also covers a start too short, cut inside its segment table or not Ogg at all, which
// is Vorbis for the Vorbis decoder to read or refuse.
func TestOggCodecNames(t *testing.T) {
	t.Parallel()

	opus, err := os.ReadFile(filepath.Join("..", "testdata", "opus-44k.opus"))
	require.NoError(t, err)

	flac := oggPage(1, true, []byte("\x7fFLAC\x01\x00"))

	tests := map[string]struct {
		head []byte
		want audio.Codec
	}{
		"opus file":    {head: opus, want: audio.CodecOpus},
		"flac in ogg":  {head: flac, want: audio.CodecOggFLAC},
		"short":        {head: []byte("OggS"), want: audio.CodecVorbis},
		"not ogg":      {head: []byte("ID3 and then some more bytes than a page header"), want: audio.CodecVorbis},
		"cut segments": {head: flac[:oggPageHeader], want: audio.CodecVorbis},
	}

	for name, tt := range tests {
		t.Run(name, func(t *testing.T) {
			t.Parallel()

			_, codec, err := oggCodec(io.NopCloser(bytes.NewReader(tt.head)))
			require.NoError(t, err)
			assert.Equal(t, tt.want, codec)
		})
	}
}

// TestOpenOpusInOgg covers an Ogg stream that carries Opus: it goes to ffmpeg, so
// without ffmpeg it asks for it rather than failing in the Vorbis decoder.
func TestOpenOpusInOgg(t *testing.T) {
	t.Parallel()

	data, err := os.ReadFile(filepath.Join("..", "testdata", "opus-44k.opus"))
	require.NoError(t, err)

	_, err = Open(t.Context(), Input{Body: io.NopCloser(bytes.NewReader(data)), Codec: audio.CodecOgg}, nil)
	require.ErrorIs(t, err, ErrNeedsFFmpeg)
}
