// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package audio

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// TestOggCodec covers naming the codec in an Ogg stream's first page: Vorbis plays natively,
// Opus and FLAC go to ffmpeg, and a start too short or not Ogg at all is left to the Vorbis
// decoder to refuse.
func TestOggCodec(t *testing.T) {
	t.Parallel()

	vorbis, err := os.ReadFile(filepath.Join("testdata", "vorbis-44k.ogg"))
	require.NoError(t, err)

	opus, err := os.ReadFile(filepath.Join("testdata", "opus-44k.opus"))
	require.NoError(t, err)

	// page builds the start of an Ogg stream whose first packet starts with packet.
	page := func(packet string) []byte {
		head := append([]byte("OggS"), make([]byte, oggPageHeader-4)...)
		head[oggSegmentsAt] = 1

		return append(append(head, byte(len(packet))), packet...)
	}

	tests := map[string]struct {
		head []byte
		want Codec
	}{
		"vorbis file":  {head: vorbis[:OggHeadSize], want: CodecVorbis},
		"opus file":    {head: opus[:OggHeadSize], want: CodecFFmpeg},
		"flac in ogg":  {head: page("\x7fFLAC\x01\x00"), want: CodecFFmpeg},
		"short":        {head: []byte("OggS"), want: CodecVorbis},
		"not ogg":      {head: []byte("ID3 and then some more bytes than a page header"), want: CodecVorbis},
		"cut segments": {head: append(page("OpusHead")[:oggPageHeader-1], 200), want: CodecVorbis},
	}

	for name, tt := range tests {
		t.Run(name, func(t *testing.T) {
			t.Parallel()

			assert.Equal(t, tt.want, OggCodec(tt.head))
		})
	}
}
