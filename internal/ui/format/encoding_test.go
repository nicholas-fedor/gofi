// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package format

import (
	"strconv"
	"testing"

	"github.com/stretchr/testify/assert"
)

// TestCodec covers the codecs named by a word showing capitalized, in any case they arrive
// in, and every other label showing as it arrives.
func TestCodec(t *testing.T) {
	t.Parallel()

	tests := map[string]string{
		"VORBIS": "Vorbis", "vorbis": "Vorbis", "Vorbis": "Vorbis", "OPUS": "Opus", "MP3": "MP3", "FLAC": "FLAC",
		"HLS/AAC": "HLS/AAC", "": "",
	}

	for label, want := range tests {
		t.Run(label, func(t *testing.T) {
			t.Parallel()

			assert.Equal(t, want, Codec(label))
		})
	}
}

// TestRate covers sample rates in kHz with as many decimals as they need, and no text for a
// rate that is not known.
func TestRate(t *testing.T) {
	t.Parallel()

	tests := map[int]string{44100: "44.1 kHz", 48000: "48 kHz", 88200: "88.2 kHz", 8000: "8 kHz", 0: "", -1: ""}

	for rate, want := range tests {
		t.Run(strconv.Itoa(rate), func(t *testing.T) {
			t.Parallel()

			assert.Equal(t, want, Rate(rate))
		})
	}
}
