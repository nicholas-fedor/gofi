// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package codecs

import (
	"testing"

	"github.com/stretchr/testify/assert"

	"github.com/nicholas-fedor/gofi/internal/media"
)

// TestForMIME covers known types with parameters and in any case, and unknown or broken ones.
func TestForMIME(t *testing.T) {
	t.Parallel()

	for contentType, want := range map[string]media.Codec{
		"audio/flac": media.CodecFLAC, "Audio/MPEG; charset=binary": media.CodecMP3, "application/ogg": media.CodecOgg,
		"audio/wave": media.CodecWAV, "audio/x-aiff": media.CodecAIFF, "audio/x-ape": media.CodecAPE,
		"audio/x-wavpack": media.CodecWavPack,
	} {
		assert.Equal(t, want, ForMIME(contentType), contentType)
	}

	for _, contentType := range []string{"audio/midi", "%%%", ""} {
		assert.Equal(t, media.CodecUnknown, ForMIME(contentType), contentType)
	}
}
