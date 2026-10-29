// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package ffmpeg

import (
	"testing"

	"github.com/stretchr/testify/assert"

	"github.com/nicholas-fedor/gofi/internal/audio/codecs"
	"github.com/nicholas-fedor/gofi/internal/audio/decode"
	"github.com/nicholas-fedor/gofi/internal/audio/output"
	"github.com/nicholas-fedor/gofi/internal/media"
)

// TestNative covers which formats gofi decodes itself, by their extensions: MP3, FLAC, Ogg and
// WAV. It also covers that the formats only ffmpeg decodes and an unknown one are not native.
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

// TestSupportFor covers each label with ffmpeg installed and without it. The codecs gofi decodes
// itself decode natively either way. The formats only ffmpeg decodes need it. Unknown labels stay
// unknown.
func TestSupportFor(t *testing.T) {
	t.Parallel()

	ff := &Decoder{path: "/usr/bin/ffmpeg", rate: output.DefaultSampleRate}

	tests := []struct {
		// label is the codec label.
		label string
		// withFFmpeg is the decoder when ffmpeg is installed.
		withFFmpeg Support
		// without is the decoder when it is not.
		without Support
	}{
		{label: "MP3", withFFmpeg: SupportNative, without: SupportNative},
		{label: "flac", withFFmpeg: SupportNative, without: SupportNative},
		{label: "VORBIS", withFFmpeg: SupportNative, without: SupportNative},
		{label: "Vorbis", withFFmpeg: SupportNative, without: SupportNative},
		{label: "OGG", withFFmpeg: SupportNative, without: SupportNative},
		{label: "OGA", withFFmpeg: SupportNative, without: SupportNative},
		{label: "WAV", withFFmpeg: SupportNative, without: SupportNative},
		{label: "AAC", withFFmpeg: SupportFFmpeg, without: SupportNeedsFFmpeg},
		{label: " aac ", withFFmpeg: SupportFFmpeg, without: SupportNeedsFFmpeg},
		{label: "ALAC", withFFmpeg: SupportFFmpeg, without: SupportNeedsFFmpeg},
		{label: "M4A", withFFmpeg: SupportFFmpeg, without: SupportNeedsFFmpeg},
		{label: "M4B", withFFmpeg: SupportFFmpeg, without: SupportNeedsFFmpeg},
		{label: "MP4", withFFmpeg: SupportFFmpeg, without: SupportNeedsFFmpeg},
		{label: "OPUS", withFFmpeg: SupportFFmpeg, without: SupportNeedsFFmpeg},
		{label: "WEBM", withFFmpeg: SupportFFmpeg, without: SupportNeedsFFmpeg},
		{label: "MKA", withFFmpeg: SupportFFmpeg, without: SupportNeedsFFmpeg},
		{label: "WMA", withFFmpeg: SupportFFmpeg, without: SupportNeedsFFmpeg},
		{label: "AIF", withFFmpeg: SupportFFmpeg, without: SupportNeedsFFmpeg},
		{label: "AIFF", withFFmpeg: SupportFFmpeg, without: SupportNeedsFFmpeg},
		{label: "APE", withFFmpeg: SupportFFmpeg, without: SupportNeedsFFmpeg},
		{label: "WV", withFFmpeg: SupportFFmpeg, without: SupportNeedsFFmpeg},
		{label: "HLS/AAC", withFFmpeg: SupportUnknown, without: SupportUnknown},
		{label: "MIDI", withFFmpeg: SupportUnknown, without: SupportUnknown},
		{label: "EAC3", withFFmpeg: SupportUnknown, without: SupportUnknown},
		{label: "mpeg", withFFmpeg: SupportUnknown, without: SupportUnknown},
		{label: "unknown", withFFmpeg: SupportUnknown, without: SupportUnknown},
		{label: " ", withFFmpeg: SupportUnknown, without: SupportUnknown},
		{label: "", withFFmpeg: SupportUnknown, without: SupportUnknown},
	}

	for _, tt := range tests {
		t.Run(tt.label, func(t *testing.T) {
			t.Parallel()

			assert.Equal(t, tt.withFFmpeg, SupportFor(tt.label, ff), "with ffmpeg")
			assert.Equal(t, tt.without, SupportFor(tt.label, nil), "without ffmpeg")
		})
	}
}

// TestSupportString covers each decoder's display name, including values out of range.
func TestSupportString(t *testing.T) {
	t.Parallel()

	tests := map[Support]string{
		SupportNative:      "native",
		SupportFFmpeg:      "ffmpeg",
		SupportNeedsFFmpeg: "needs ffmpeg",
		SupportUnknown:     "unknown",
		Support(9):         "support(9)",
	}

	for decoder, want := range tests {
		assert.Equal(t, want, decoder.String())
	}
}
