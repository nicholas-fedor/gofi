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

// flacInOgg is the first page of an Ogg stream of FLAC audio, after RFC 3533.
//
// Its 27-byte header begins logical stream 1 and includes the page's CRC-32. It starts with FLAC's
// Ogg magic, which a segment table of one entry and then the one 7-byte packet follow.
var flacInOgg = []byte("OggS\x00\x02" + // capture pattern, version, flags (begins the stream)
	"\x00\x00\x00\x00\x00\x00\x00\x00" + // granule position
	"\x01\x00\x00\x00" + // the stream's serial number
	"\x00\x00\x00\x00" + // the page's sequence number
	"\x54\xa7\x5b\x43" + // checksum
	"\x01\x07" + // segment count, then the one segment's size
	"\x7fFLAC\x01\x00")

// flacInOggHeader is the size of the page's header in flacInOgg, before its segment table.
const flacInOggHeader = 27

// errOggDown is the failure of a stream that drops while its codec is read.
var errOggDown = errors.New("connection reset")

// TestOggCodecBodies covers naming the codec of an Ogg body and reading it from its start again. A
// file seeks back, and a stream gets the bytes it lost put back. A failed read is an error.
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

// TestOggCodecNames covers naming the codec in an Ogg body's first page, where Opus and FLAC have
// their own magic. A start that is too short, cut inside its segment table, or not Ogg at all
// counts as Vorbis, for the Vorbis decoder to read or refuse.
func TestOggCodecNames(t *testing.T) {
	t.Parallel()

	opus := fixture(t, "opus-44k.opus")

	tests := map[string]struct {
		head []byte
		want audio.Codec
	}{
		"opus file":    {head: opus, want: audio.CodecOpus},
		"flac in ogg":  {head: flacInOgg, want: audio.CodecOggFLAC},
		"short":        {head: []byte("OggS"), want: audio.CodecVorbis},
		"not ogg":      {head: []byte("ID3 and then some more bytes than a page header"), want: audio.CodecVorbis},
		"cut segments": {head: flacInOgg[:flacInOggHeader], want: audio.CodecVorbis},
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

// TestOpenOpusInOgg covers an Ogg stream of Opus audio, which goes to ffmpeg. Without ffmpeg, the
// open fails with the error that ffmpeg is needed, and not in the Vorbis decoder.
func TestOpenOpusInOgg(t *testing.T) {
	t.Parallel()

	data := fixture(t, "opus-44k.opus")

	_, err := Open(t.Context(), Input{Body: io.NopCloser(bytes.NewReader(data)), Codec: audio.CodecOgg}, nil)
	require.ErrorIs(t, err, ErrNeedsFFmpeg)
}
