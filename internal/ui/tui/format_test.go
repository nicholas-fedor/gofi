// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package tui

import (
	"strconv"
	"testing"

	"github.com/stretchr/testify/assert"

	"github.com/nicholas-fedor/gofi/internal/playback"
)

// TestFormatText covers the format line: the codec as the boards case it, the bit depth, the
// sample rate in kHz and the bitrate with a thousands separator, each left out when unknown.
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
		{
			"bitrate",
			playback.Format{Codec: "FLAC", BitDepth: 16, SampleRate: 44100, Bitrate: 1011},
			"FLAC · 16-bit · 44.1 kHz · 1,011 kbps",
		},
		{"bitrate only", playback.Format{Codec: "", BitDepth: 0, SampleRate: 0, Bitrate: 320}, "320 kbps"},
		{"negative bitrate", playback.Format{Codec: "MP3", BitDepth: 0, SampleRate: 0, Bitrate: -1}, "MP3"},
		{"word codec", playback.Format{Codec: "VORBIS", BitDepth: 0, SampleRate: 44100}, "Vorbis · 44.1 kHz"},
		{"unknown", playback.Format{}, ""},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			assert.Equal(t, tt.want, formatText(tt.format))
		})
	}
}

// TestStreamFormatText covers the radio player's format line: the codec and the bitrate, a
// variable bitrate marked approximate, and ICY last when the stream sends its metadata.
func TestStreamFormatText(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name   string
		stream playback.Stream
		want   string
	}{
		{"board", playback.Stream{Format: playback.Format{Codec: "MP3", Bitrate: 128}, ICY: true}, "MP3 · 128 kbps · ICY"},
		{
			"variable",
			playback.Stream{Format: playback.Format{Codec: "FLAC", Bitrate: 900}, Variable: true, ICY: true},
			"FLAC · ~900 kbps · ICY",
		},
		{"no metadata", playback.Stream{Format: playback.Format{Codec: "AAC", Bitrate: 1411}}, "AAC · 1,411 kbps"},
		{"metadata only", playback.Stream{ICY: true}, "ICY"},
		{"variable without bitrate", playback.Stream{Format: playback.Format{Codec: "FLAC"}, Variable: true}, "FLAC"},
		{"nothing", playback.Stream{}, ""},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			assert.Equal(t, tt.want, streamFormatText(&tt.stream))
		})
	}
}

// TestCodecText covers the codecs named by a word showing capitalized, in any case they arrive
// in, and every other label showing as it arrives.
func TestCodecText(t *testing.T) {
	t.Parallel()

	tests := map[string]string{
		"VORBIS": "Vorbis", "vorbis": "Vorbis", "Vorbis": "Vorbis", "OPUS": "Opus", "MP3": "MP3", "FLAC": "FLAC",
		"HLS/AAC": "HLS/AAC", "": "",
	}

	for label, want := range tests {
		t.Run(label, func(t *testing.T) {
			t.Parallel()

			assert.Equal(t, want, codecText(label))
		})
	}
}

// TestRateText covers sample rates in kHz with as many decimals as they need, and no text for a
// rate that is not known.
func TestRateText(t *testing.T) {
	t.Parallel()

	tests := map[int]string{44100: "44.1 kHz", 48000: "48 kHz", 88200: "88.2 kHz", 8000: "8 kHz", 0: "", -1: ""}

	for rate, want := range tests {
		t.Run(strconv.Itoa(rate), func(t *testing.T) {
			t.Parallel()

			assert.Equal(t, want, rateText(rate))
		})
	}
}
