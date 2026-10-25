// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package sources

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

	"github.com/nicholas-fedor/gofi/internal/audio/decode"
	"github.com/nicholas-fedor/gofi/internal/media"
)

// errOggDown is the failure of a stream that drops while its codec is read.
var errOggDown = errors.New("connection reset")

// TestOggCodecBodies covers naming the codec of an Ogg body and reading it from its start again:
// a file seeks back, a stream gets the bytes it lost put back, and a failed read is an error.
func TestOggCodecBodies(t *testing.T) {
	t.Parallel()

	path := filepath.Join("..", "audio", "testdata", "opus-44k.opus")

	data, err := os.ReadFile(path)
	require.NoError(t, err)
	require.FileExists(t, path)

	file, err := os.Open(path)
	require.NoError(t, err)

	body, codec, err := oggCodec(file)
	require.NoError(t, err)
	assert.Equal(t, media.CodecOpus, codec)

	got, err := io.ReadAll(body)
	require.NoError(t, err)
	require.NoError(t, body.Close())
	assert.Equal(t, data, got, "the file reads from its start")

	body, codec, err = oggCodec(io.NopCloser(bytes.NewReader(data)))
	require.NoError(t, err)
	assert.Equal(t, media.CodecOpus, codec)

	got, err = io.ReadAll(body)
	require.NoError(t, err)
	assert.Equal(t, data, got, "the stream reads from its start")

	_, _, err = oggCodec(io.NopCloser(iotest.ErrReader(errOggDown)))
	require.ErrorIs(t, err, errOggDown)
}

// TestDecodeOpusInOgg covers a station named .ogg that carries Opus: it goes to ffmpeg, so
// without ffmpeg it asks for it rather than failing in the Vorbis decoder.
func TestDecodeOpusInOgg(t *testing.T) {
	t.Parallel()

	data, err := os.ReadFile(filepath.Join("..", "audio", "testdata", "opus-44k.opus"))
	require.NoError(t, err)

	_, err = decodeStream(t.Context(), &media.Stream{Body: io.NopCloser(bytes.NewReader(data)), Codec: media.CodecOgg}, nil, 0)
	require.ErrorIs(t, err, decode.ErrNeedsFFmpeg)
}
