// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package codecs

import (
	"testing"

	"github.com/stretchr/testify/assert"

	"github.com/nicholas-fedor/gofi/internal/media"
)

// TestForExtension covers every extension gofi decodes naming its codec in any case, with the
// label each shows. It also covers names without a known extension.
func TestForExtension(t *testing.T) {
	t.Parallel()

	// tests lists each extension, its codec and the label it shows.
	tests := []struct {
		// ext is the extension.
		ext string
		// label is the codec's label.
		label string
		// codec is the codec.
		codec media.Codec
	}{
		{ext: ".mp3", label: "MP3", codec: media.CodecMP3},
		{ext: ".MP3", label: "MP3", codec: media.CodecMP3},
		{ext: ".flac", label: "FLAC", codec: media.CodecFLAC},
		{ext: ".FLAC", label: "FLAC", codec: media.CodecFLAC},
		{ext: ".ogg", label: "VORBIS", codec: media.CodecOgg},
		{ext: ".oga", label: "VORBIS", codec: media.CodecOgg},
		{ext: ".wav", label: "WAV", codec: media.CodecWAV},
		{ext: ".m4a", label: "M4A", codec: media.CodecM4A},
		{ext: ".m4b", label: "M4B", codec: media.CodecM4B},
		{ext: ".mp4", label: "MP4", codec: media.CodecMP4},
		{ext: ".aac", label: "AAC", codec: media.CodecAAC},
		{ext: ".opus", label: "OPUS", codec: media.CodecOpus},
		{ext: ".webm", label: "WEBM", codec: media.CodecWebM},
		{ext: ".mka", label: "MKA", codec: media.CodecMKA},
		{ext: ".wma", label: "WMA", codec: media.CodecWMA},
		{ext: ".aif", label: "AIF", codec: media.CodecAIF},
		{ext: ".aiff", label: "AIFF", codec: media.CodecAIFF},
		{ext: ".ape", label: "APE", codec: media.CodecAPE},
		{ext: ".wv", label: "WV", codec: media.CodecWavPack},
		{ext: ".xyz", label: "", codec: media.CodecUnknown},
		{ext: ".alac", label: "", codec: media.CodecUnknown},
		{ext: "", label: "", codec: media.CodecUnknown},
	}

	for _, tt := range tests {
		t.Run(tt.ext, func(t *testing.T) {
			t.Parallel()

			assert.Equal(t, tt.codec, ForExtension(tt.ext))
			assert.Equal(t, tt.codec, ForName("album/track"+tt.ext))
			assert.Equal(t, tt.label, ForExtension(tt.ext).String())
		})
	}

	assert.Equal(t, media.CodecUnknown, ForName("dir.flac/song"), "a directory's dot is no extension")
}

// TestForLabel covers the labels servers and gofi give naming their codecs, in any case and with
// spaces. It also covers Vorbis and ALAC by name and labels gofi does not know.
func TestForLabel(t *testing.T) {
	t.Parallel()

	tests := map[string]media.Codec{
		"mp3": media.CodecMP3, "MP3": media.CodecMP3, " flac ": media.CodecFLAC, "vorbis": media.CodecOgg,
		"VORBIS": media.CodecOgg, "ogg": media.CodecOgg, "oga": media.CodecOgg, "opus": media.CodecOpus,
		"AAC": media.CodecAAC, "alac": media.CodecALAC, "ALAC": media.CodecALAC, "m4a": media.CodecM4A,
		"M4B": media.CodecM4B, "wv": media.CodecWavPack, "WAV": media.CodecWAV,
		"": media.CodecUnknown, " ": media.CodecUnknown, "mpeg": media.CodecUnknown, "unknown": media.CodecUnknown,
		"EAC3": media.CodecUnknown, "dts": media.CodecUnknown, "HLS/AAC": media.CodecUnknown,
	}

	for label, want := range tests {
		assert.Equal(t, want, ForLabel(label), label)
	}
}

// TestLabelRoundTrip covers every label a known extension shows naming the codec it came from,
// so a label stored for a station or a track still tells what decodes it.
func TestLabelRoundTrip(t *testing.T) {
	t.Parallel()

	for _, ext := range []string{
		".mp3", ".flac", ".ogg", ".oga", ".wav", ".m4a", ".m4b", ".mp4", ".aac", ".opus", ".webm", ".mka", ".wma",
		".aif", ".aiff", ".ape", ".wv",
	} {
		assert.Equal(t, ForExtension(ext), ForLabel(ForExtension(ext).String()), ext)
	}
}

// TestExtension covers the extension each media type's codec is named with, as names built from
// a media type take it.
func TestExtension(t *testing.T) {
	t.Parallel()

	tests := map[string]string{
		"audio/flac": ".flac", "audio/x-flac": ".flac", "audio/mpeg": ".mp3", "audio/mp3": ".mp3",
		"audio/ogg": ".ogg", "audio/vorbis": ".ogg", "application/ogg": ".ogg", "audio/wav": ".wav",
		"audio/x-wav": ".wav", "audio/wave": ".wav", "audio/aac": ".aac", "audio/aacp": ".aac",
		"audio/x-aac": ".aac", "audio/mp4": ".m4a", "audio/x-m4a": ".m4a", "audio/opus": ".opus",
		"audio/webm": ".webm", "audio/aiff": ".aiff", "audio/x-aiff": ".aiff", "audio/ape": ".ape",
		"audio/x-ape": ".ape", "audio/wavpack": ".wv", "audio/x-wavpack": ".wv", "AUDIO/MPEG": ".mp3",
		"audio/mpeg; charset=utf-8": ".mp3", "video/mp4": "", "audio/x-mpegurl": "", "text/html": "",
		"garbage;;": "", "": "",
	}

	for contentType, want := range tests {
		assert.Equal(t, want, Extension(ForMIME(contentType)), contentType)
	}

	assert.Equal(t, ".ogg", Extension(media.CodecVorbis))
	assert.Equal(t, ".ogg", Extension(media.CodecOggFLAC))
	assert.Empty(t, Extension(media.CodecALAC))
}
