// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package audio

import (
	"testing"

	"github.com/stretchr/testify/assert"
)

// TestForMIME covers known types with parameters and in any case, and unknown or broken ones.
func TestForMIME(t *testing.T) {
	t.Parallel()

	for contentType, want := range map[string]Codec{
		"audio/flac": CodecFLAC, "Audio/MPEG; charset=binary": CodecMP3, "application/ogg": CodecOgg,
		"audio/wave": CodecWAV, "audio/x-aiff": CodecAIFF, "audio/x-ape": CodecAPE,
		"audio/x-wavpack": CodecWavPack,
	} {
		assert.Equal(t, want, CodecForMIME(contentType), contentType)
	}

	for _, contentType := range []string{"audio/midi", "%%%", ""} {
		assert.Equal(t, CodecUnknown, CodecForMIME(contentType), contentType)
	}
}
