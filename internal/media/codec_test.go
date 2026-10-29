// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package media

import (
	"testing"

	"github.com/stretchr/testify/assert"
)

// TestCodecString covers the label of every codec:
//   - Ogg and Vorbis in Ogg both as VORBIS.
//   - FLAC in Ogg as FLAC.
//   - the formats ffmpeg decodes by their files.
//   - nothing for an unknown codec or a value out of range.
func TestCodecString(t *testing.T) {
	t.Parallel()

	for codec := CodecUnknown; codec <= CodecWavPack; codec++ {
		if codec != CodecUnknown {
			assert.NotEmpty(t, codec.String(), "codec %d", int(codec))
		}
	}

	assert.Equal(t, "VORBIS", CodecOgg.String())
	assert.Equal(t, "VORBIS", CodecVorbis.String())
	assert.Equal(t, "FLAC", CodecOggFLAC.String())
	assert.Equal(t, "WV", CodecWavPack.String())
	assert.Empty(t, CodecUnknown.String())
	assert.Empty(t, Codec(99).String())
}
