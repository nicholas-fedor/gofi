// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package caption

import (
	"testing"

	"github.com/stretchr/testify/assert"

	"github.com/nicholas-fedor/gofi/internal/audio"
	"github.com/nicholas-fedor/gofi/internal/audio/output"
)

// TestEncoding covers the format line. It has the codec as the boards case it, the bit depth, the
// sample rate in kHz, and the bitrate with a thousands separator, each left out when unknown.
func TestEncoding(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name   string
		format audio.Format
		want   string
	}{
		{"CD", audio.Format{Codec: "FLAC", BitDepth: 16, SampleRate: 44100}, "FLAC · 16-bit · 44.1 kHz"},
		{"hi-res", audio.Format{Codec: "FLAC", BitDepth: 24, SampleRate: 96000}, "FLAC · 24-bit · 96 kHz"},
		{"lossy", audio.Format{Codec: "MP3", BitDepth: 0, SampleRate: 48000}, "MP3 · 48 kHz"},
		{"odd rate", audio.Format{Codec: "", BitDepth: 0, SampleRate: 22050}, "22.05 kHz"},
		{"codec only", audio.Format{Codec: "M4A", BitDepth: 0, SampleRate: 0}, "M4A"},
		{
			"bitrate",
			audio.Format{Codec: "FLAC", BitDepth: 16, SampleRate: 44100, Bitrate: 1011},
			"FLAC · 16-bit · 44.1 kHz · 1,011 kbps",
		},
		{"bitrate only", audio.Format{Codec: "", BitDepth: 0, SampleRate: 0, Bitrate: 320}, "320 kbps"},
		{"negative bitrate", audio.Format{Codec: "MP3", BitDepth: 0, SampleRate: 0, Bitrate: -1}, "MP3"},
		{"word codec", audio.Format{Codec: "VORBIS", BitDepth: 0, SampleRate: 44100}, "Vorbis · 44.1 kHz"},
		{"unknown", audio.Format{}, ""},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			assert.Equal(t, tt.want, Encoding(tt.format))
		})
	}
}

// TestOutput covers the output line with the backend, the rate, and the format. The backend is left
// out when the output cannot determine it, and the line of the zero device is empty.
func TestOutput(t *testing.T) {
	t.Parallel()

	// tests lists each device with the line it reads.
	tests := []struct {
		name   string
		want   string
		device output.Device
	}{
		{
			name:   "the now playing board",
			device: output.Device{Backend: "ALSA default", Format: "float32", SampleRate: 44100},
			want:   "ALSA default · 44.1 kHz · float32",
		},
		{
			name:   "no backend",
			device: output.Device{Backend: "", Format: "float32", SampleRate: 48000},
			want:   "48 kHz · float32",
		},
		{
			name:   "the null output",
			device: output.Device{Backend: "null", Format: "float32", SampleRate: 44100},
			want:   "null · 44.1 kHz · float32",
		},
		{name: "the zero device", device: output.Device{Backend: "", Format: "", SampleRate: 0}, want: ""},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			assert.Equal(t, tt.want, Output(tt.device))
		})
	}
}

// TestStreamEncoding covers the radio player's format line with the codec and the bitrate, marked
// approximate when it varies, and ICY last when the stream sends its metadata.
func TestStreamEncoding(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name   string
		stream audio.Live
		want   string
	}{
		{"board", audio.Live{Format: audio.Format{Codec: "MP3", Bitrate: 128}, ICY: true}, "MP3 · 128 kbps · ICY"},
		{
			"variable",
			audio.Live{Format: audio.Format{Codec: "FLAC", Bitrate: 900}, Variable: true, ICY: true},
			"FLAC · ~900 kbps · ICY",
		},
		{"no metadata", audio.Live{Format: audio.Format{Codec: "AAC", Bitrate: 1411}}, "AAC · 1,411 kbps"},
		{"metadata only", audio.Live{ICY: true}, "ICY"},
		{"variable without bitrate", audio.Live{Format: audio.Format{Codec: "FLAC"}, Variable: true}, "FLAC"},
		{"nothing", audio.Live{}, ""},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			assert.Equal(t, tt.want, StreamEncoding(&tt.stream))
		})
	}
}
