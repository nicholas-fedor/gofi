// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package httpx

import (
	"testing"

	"github.com/stretchr/testify/assert"
)

// TestAudioExtension covers known types with parameters and in any case, and unknown or broken
// ones.
func TestAudioExtension(t *testing.T) {
	t.Parallel()

	for contentType, want := range map[string]string{
		"audio/flac": ".flac", "Audio/MPEG; charset=binary": ".mp3", "application/ogg": ".ogg", "audio/wave": ".wav",
		"audio/x-aiff": ".aiff", "audio/x-ape": ".ape", "audio/x-wavpack": ".wv",
	} {
		ext, ok := AudioExtension(contentType)
		assert.True(t, ok, contentType)
		assert.Equal(t, want, ext, contentType)
	}

	for _, contentType := range []string{"audio/midi", "%%%", ""} {
		_, ok := AudioExtension(contentType)
		assert.False(t, ok, contentType)
	}
}
