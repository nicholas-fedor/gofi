// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package tui

import (
	"testing"

	"github.com/stretchr/testify/assert"

	"github.com/nicholas-fedor/gofi/internal/playback"
)

// TestFormatText covers the format line: the codec, the bit depth and the sample rate in kHz,
// each left out when unknown.
func TestFormatText(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name   string
		format playback.Format
		want   string
	}{
		{"CD", playback.Format{Codec: "FLAC", BitDepth: 16, SampleRate: 44100}, "FLAC · 16-bit · 44.1 kHz"},
		{"hi-res", playback.Format{Codec: "FLAC", BitDepth: 24, SampleRate: 96000}, "FLAC · 24-bit · 96 kHz"},
		{"lossy", playback.Format{Codec: "MP3", BitDepth: 0, SampleRate: 48000}, "MP3 · 48 kHz"},
		{"odd rate", playback.Format{Codec: "", BitDepth: 0, SampleRate: 22050}, "22.05 kHz"},
		{"codec only", playback.Format{Codec: "M4A", BitDepth: 0, SampleRate: 0}, "M4A"},
		{"unknown", playback.Format{}, ""},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			assert.Equal(t, tt.want, formatText(tt.format))
		})
	}
}
