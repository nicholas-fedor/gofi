// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package audio

import (
	"testing"

	"github.com/stretchr/testify/assert"
)

// codecExtensions lists every extension [CodecForName] knows, so the label tests cover each
// label a file or a station's stream can produce.
var codecExtensions = []string{
	".mp3", ".flac", ".ogg", ".oga", ".wav", ".m4a", ".m4b", ".mp4", ".aac", ".opus", ".webm", ".mka",
	".wma", ".aif", ".aiff", ".ape", ".wv",
}

// TestCodecLabel covers labels naming the codec gofi decodes a file with, the format of a file
// ffmpeg decodes, and names without a known extension.
func TestCodecLabel(t *testing.T) {
	t.Parallel()

	tests := map[string]string{
		"station.mp3":       "MP3",
		"Song.FLAC":         "FLAC",
		"station.ogg":       "VORBIS",
		"take.oga":          "VORBIS",
		"take.wav":          "WAV",
		"station.aac":       "AAC",
		"album/track.m4a":   "M4A",
		"station.opus":      "OPUS",
		"station.webm":      "WEBM",
		"notes.txt":         "TXT",
		"no-extension":      "",
		"dir.with.dots/raw": "",
	}

	for name, want := range tests {
		assert.Equal(t, want, CodecLabel(name), name)
	}
}

// TestCodecLabelRoundTrip covers every label [CodecLabel] gives naming the codec it was made from,
// so a label stored for a station or a track still tells what decodes it.
func TestCodecLabelRoundTrip(t *testing.T) {
	t.Parallel()

	for _, ext := range codecExtensions {
		name := "station" + ext
		assert.Equal(t, CodecForName(name), codecForLabel(CodecLabel(name)), name)
	}
}

// TestDecoderFor covers each label with ffmpeg installed and without it: gofi's own codecs decode
// natively either way, the formats only ffmpeg decodes need it, and unknown labels stay unknown.
func TestDecoderFor(t *testing.T) {
	t.Parallel()

	ff := &FFmpeg{path: "/usr/bin/ffmpeg", rate: DefaultSampleRate}

	tests := []struct {
		// label is the codec label.
		label string
		// withFFmpeg is the decoder when ffmpeg is installed.
		withFFmpeg Decoder
		// without is the decoder when it is not.
		without Decoder
	}{
		{label: "MP3", withFFmpeg: DecoderNative, without: DecoderNative},
		{label: "flac", withFFmpeg: DecoderNative, without: DecoderNative},
		{label: "VORBIS", withFFmpeg: DecoderNative, without: DecoderNative},
		{label: "Vorbis", withFFmpeg: DecoderNative, without: DecoderNative},
		{label: "OGG", withFFmpeg: DecoderNative, without: DecoderNative},
		{label: "OGA", withFFmpeg: DecoderNative, without: DecoderNative},
		{label: "WAV", withFFmpeg: DecoderNative, without: DecoderNative},
		{label: "AAC", withFFmpeg: DecoderFFmpeg, without: DecoderNeedsFFmpeg},
		{label: " aac ", withFFmpeg: DecoderFFmpeg, without: DecoderNeedsFFmpeg},
		{label: "ALAC", withFFmpeg: DecoderFFmpeg, without: DecoderNeedsFFmpeg},
		{label: "M4A", withFFmpeg: DecoderFFmpeg, without: DecoderNeedsFFmpeg},
		{label: "M4B", withFFmpeg: DecoderFFmpeg, without: DecoderNeedsFFmpeg},
		{label: "MP4", withFFmpeg: DecoderFFmpeg, without: DecoderNeedsFFmpeg},
		{label: "OPUS", withFFmpeg: DecoderFFmpeg, without: DecoderNeedsFFmpeg},
		{label: "WEBM", withFFmpeg: DecoderFFmpeg, without: DecoderNeedsFFmpeg},
		{label: "MKA", withFFmpeg: DecoderFFmpeg, without: DecoderNeedsFFmpeg},
		{label: "WMA", withFFmpeg: DecoderFFmpeg, without: DecoderNeedsFFmpeg},
		{label: "AIF", withFFmpeg: DecoderFFmpeg, without: DecoderNeedsFFmpeg},
		{label: "AIFF", withFFmpeg: DecoderFFmpeg, without: DecoderNeedsFFmpeg},
		{label: "APE", withFFmpeg: DecoderFFmpeg, without: DecoderNeedsFFmpeg},
		{label: "WV", withFFmpeg: DecoderFFmpeg, without: DecoderNeedsFFmpeg},
		{label: "HLS/AAC", withFFmpeg: DecoderUnknown, without: DecoderUnknown},
		{label: "MIDI", withFFmpeg: DecoderUnknown, without: DecoderUnknown},
		{label: "", withFFmpeg: DecoderUnknown, without: DecoderUnknown},
	}

	for _, tt := range tests {
		t.Run(tt.label, func(t *testing.T) {
			t.Parallel()

			assert.Equal(t, tt.withFFmpeg, DecoderFor(tt.label, ff), "with ffmpeg")
			assert.Equal(t, tt.without, DecoderFor(tt.label, nil), "without ffmpeg")
		})
	}
}

// TestDecoderString covers each decoder's display name, including values out of range.
func TestDecoderString(t *testing.T) {
	t.Parallel()

	tests := map[Decoder]string{
		DecoderNative:      "native",
		DecoderFFmpeg:      "ffmpeg",
		DecoderNeedsFFmpeg: "needs ffmpeg",
		DecoderUnknown:     "unknown",
		Decoder(9):         "decoder(9)",
	}

	for decoder, want := range tests {
		assert.Equal(t, want, decoder.String())
	}
}
