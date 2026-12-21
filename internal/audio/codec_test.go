// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package audio

import (
	"testing"

	"github.com/stretchr/testify/assert"
)

// TestCodecString covers the label of every codec:
//   - Ogg and Vorbis in Ogg both as "VORBIS".
//   - FLAC in Ogg as "FLAC".
//   - the formats ffmpeg decodes by their files.
//   - nothing for an unknown codec or a value out of range.
func TestCodecString(t *testing.T) {
	t.Parallel()

	for codec := CodecUnknown; codec <= CodecWavPack; codec++ {
		if codec != CodecUnknown {
			assert.NotEmpty(t, codec.String(), "codec %d", int(codec))
		}
	}

	assert.Equal(t, "VORBIS", CodecOgg.String())
	assert.Equal(t, "VORBIS", CodecVorbis.String())
	assert.Equal(t, "FLAC", CodecOggFLAC.String())
	assert.Equal(t, "WV", CodecWavPack.String())
	assert.Empty(t, CodecUnknown.String())
	assert.Empty(t, Codec(99).String())
}

// TestForExtension covers the codec of each extension gofi decodes, in upper and lower case, with
// the label each shows, and names without a known extension.
func TestForExtension(t *testing.T) {
	t.Parallel()

	// tests lists each extension, its codec, and the label it shows.
	tests := []struct {
		// ext is the extension.
		ext string
		// label is the codec's label.
		label string
		// codec is what the extension gives.
		codec Codec
	}{
		{ext: ".mp3", label: "MP3", codec: CodecMP3},
		{ext: ".MP3", label: "MP3", codec: CodecMP3},
		{ext: ".mp2", label: "MP2", codec: CodecMP2},
		{ext: ".MPA", label: "MP2", codec: CodecMP2},
		{ext: ".flac", label: "FLAC", codec: CodecFLAC},
		{ext: ".FLAC", label: "FLAC", codec: CodecFLAC},
		{ext: ".ogg", label: "VORBIS", codec: CodecOgg},
		{ext: ".oga", label: "VORBIS", codec: CodecOgg},
		{ext: ".wav", label: "WAV", codec: CodecWAV},
		{ext: ".m4a", label: "M4A", codec: CodecM4A},
		{ext: ".m4b", label: "M4B", codec: CodecM4B},
		{ext: ".mp4", label: "MP4", codec: CodecMP4},
		{ext: ".aac", label: "AAC", codec: CodecAAC},
		{ext: ".opus", label: "OPUS", codec: CodecOpus},
		{ext: ".webm", label: "WEBM", codec: CodecWebM},
		{ext: ".mka", label: "MKA", codec: CodecMKA},
		{ext: ".wma", label: "WMA", codec: CodecWMA},
		{ext: ".aif", label: "AIF", codec: CodecAIF},
		{ext: ".aiff", label: "AIFF", codec: CodecAIFF},
		{ext: ".ape", label: "APE", codec: CodecAPE},
		{ext: ".wv", label: "WV", codec: CodecWavPack},
		{ext: ".xyz", label: "", codec: CodecUnknown},
		{ext: ".alac", label: "", codec: CodecUnknown},
		{ext: "", label: "", codec: CodecUnknown},
	}

	for _, tt := range tests {
		t.Run(tt.ext, func(t *testing.T) {
			t.Parallel()

			assert.Equal(t, tt.codec, CodecForExtension(tt.ext))
			assert.Equal(t, tt.codec, CodecForName("album/track"+tt.ext))
			assert.Equal(t, tt.label, CodecForExtension(tt.ext).String())
		})
	}

	assert.Equal(t, CodecUnknown, CodecForName("dir.flac/song"), "a directory's dot is no extension")
}

// TestForLabel covers the labels servers and gofi give naming their codecs, in any case and with
// spaces. It also covers Vorbis and ALAC by name and labels gofi does not know.
func TestForLabel(t *testing.T) {
	t.Parallel()

	tests := map[string]Codec{
		"mp3": CodecMP3, "MP3": CodecMP3, " flac ": CodecFLAC, "vorbis": CodecOgg,
		"VORBIS": CodecOgg, "ogg": CodecOgg, "oga": CodecOgg, "opus": CodecOpus,
		"AAC": CodecAAC, "alac": CodecALAC, "ALAC": CodecALAC, "m4a": CodecM4A,
		"M4B": CodecM4B, "wv": CodecWavPack, "WAV": CodecWAV,
		"": CodecUnknown, " ": CodecUnknown, "mpeg": CodecUnknown, "unknown": CodecUnknown,
		"EAC3": CodecUnknown, "dts": CodecUnknown, "HLS/AAC": CodecUnknown,
	}

	for label, want := range tests {
		assert.Equal(t, want, CodecForLabel(label), label)
	}
}

// TestLabelRoundTrip covers the label of each known extension giving back the codec it came
// from. A label stored for a station or a track then still says what decodes it.
func TestLabelRoundTrip(t *testing.T) {
	t.Parallel()

	for _, ext := range []string{
		".mp3", ".flac", ".ogg", ".oga", ".wav", ".m4a", ".m4b", ".mp4", ".aac", ".opus", ".webm", ".mka", ".wma",
		".aif", ".aiff", ".ape", ".wv", ".mp2", ".mpa",
	} {
		assert.Equal(t, CodecForExtension(ext), CodecForLabel(CodecForExtension(ext).String()), ext)
	}
}

// TestForMIME covers known types with parameters and in any case, and unknown or broken ones.
func TestForMIME(t *testing.T) {
	t.Parallel()

	for contentType, want := range map[string]Codec{
		"audio/flac": CodecFLAC, "Audio/MPEG; charset=binary": CodecMP3, "application/ogg": CodecOgg,
		"audio/wave": CodecWAV, "audio/x-aiff": CodecAIFF, "audio/x-ape": CodecAPE,
		"audio/x-wavpack": CodecWavPack,
	} {
		assert.Equal(t, want, CodecForMIME(contentType), contentType)
	}

	for _, contentType := range []string{"audio/midi", "%%%", ""} {
		assert.Equal(t, CodecUnknown, CodecForMIME(contentType), contentType)
	}
}
