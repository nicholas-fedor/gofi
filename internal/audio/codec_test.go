// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package audio

import (
	"testing"

	"github.com/stretchr/testify/assert"

	"github.com/nicholas-fedor/gofi/internal/audio/codecs"
	"github.com/nicholas-fedor/gofi/internal/audio/decode"
	"github.com/nicholas-fedor/gofi/internal/audio/output"
	"github.com/nicholas-fedor/gofi/internal/media"
)

// TestNative covers which formats gofi decodes itself, by their extensions: MP3, FLAC, Ogg and
// WAV, and not the formats only ffmpeg decodes or an unknown one.
func TestNative(t *testing.T) {
	t.Parallel()

	for _, ext := range []string{".mp3", ".MP3", ".flac", ".FLAC", ".ogg", ".oga", ".wav"} {
		assert.True(t, decode.Native(codecs.ForExtension(ext)), ext)
	}

	for _, ext := range []string{
		".m4a", ".m4b", ".mp4", ".aac", ".opus", ".webm", ".mka", ".wma", ".aif", ".aiff", ".ape", ".wv", ".xyz", "",
	} {
		assert.False(t, decode.Native(codecs.ForExtension(ext)), ext)
	}

	assert.True(t, decode.Native(media.CodecVorbis))
	assert.False(t, decode.Native(media.CodecOpus))
	assert.False(t, decode.Native(media.CodecOggFLAC))
}

// TestDecoderFor covers each label with ffmpeg installed and without it: gofi's own codecs decode
// natively either way, the formats only ffmpeg decodes need it, and unknown labels stay unknown.
func TestDecoderFor(t *testing.T) {
	t.Parallel()

	ff := &FFmpeg{path: "/usr/bin/ffmpeg", rate: output.DefaultSampleRate}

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
		{label: "EAC3", withFFmpeg: DecoderUnknown, without: DecoderUnknown},
		{label: "mpeg", withFFmpeg: DecoderUnknown, without: DecoderUnknown},
		{label: "unknown", withFFmpeg: DecoderUnknown, without: DecoderUnknown},
		{label: " ", withFFmpeg: DecoderUnknown, without: DecoderUnknown},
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
