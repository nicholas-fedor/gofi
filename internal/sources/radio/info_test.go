// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package radio

import (
	"net/http"
	"strings"
	"testing"
	"unicode/utf8"

	"github.com/stretchr/testify/assert"

	"github.com/nicholas-fedor/gofi/internal/audio"
	"github.com/nicholas-fedor/gofi/internal/httpx"
	"github.com/nicholas-fedor/gofi/internal/media"
	"github.com/nicholas-fedor/gofi/internal/playback"
)

// TestStreamInfo covers reading every header a station sends, a lossless stream's bitrate
// counting as variable, and a station that sends none of them.
func TestStreamInfo(t *testing.T) {
	t.Parallel()

	header := http.Header{}
	header.Set("Icy-Name", "SomaFM: Groove Salad")
	header.Set("Icy-Genre", "Ambient Chill")
	header.Set("Icy-Description", "A nicely chilled plate of ambient beats and grooves.")
	header.Set("Icy-Br", "128")

	assert.Equal(t, playback.Stream{
		Name:        "SomaFM: Groove Salad",
		Genre:       "Ambient Chill",
		Description: "A nicely chilled plate of ambient beats and grooves.",
		Format:      media.Format{Codec: "MP3", BitDepth: 0, SampleRate: 0, Bitrate: 128},
		Variable:    false,
		ICY:         true,
	}, streamInfo(header, "station.mp3", 16000))

	assert.Equal(t, playback.Stream{
		Name: "", Genre: "", Description: "",
		Format:   media.Format{Codec: "FLAC", BitDepth: 0, SampleRate: 0, Bitrate: 0},
		Variable: true,
		ICY:      false,
	}, streamInfo(http.Header{}, "station.flac", 0))
}

// TestStreamInfoCodecs covers the codec label of every media type a station may send, each
// naming a codec gofi or ffmpeg decodes.
func TestStreamInfoCodecs(t *testing.T) {
	t.Parallel()

	tests := map[string]string{
		"audio/mpeg":      "MP3",
		"audio/flac":      "FLAC",
		"application/ogg": "VORBIS",
		"audio/wav":       "WAV",
		"audio/aacp":      "AAC",
		"audio/mp4":       "M4A",
		"audio/opus":      "OPUS",
		"audio/webm":      "WEBM",
	}

	for contentType, want := range tests {
		ext, ok := httpx.AudioExtension(contentType)
		assert.True(t, ok, contentType)

		codec := streamInfo(http.Header{}, "station"+ext, 0).Format.Codec
		assert.Equal(t, want, codec, contentType)
		assert.NotEqual(t, audio.DecoderUnknown, audio.DecoderFor(codec, nil), contentType)
	}
}

// TestBitrate covers plain, padded and repeated icy-br values, and values that hold no bitrate.
func TestBitrate(t *testing.T) {
	t.Parallel()

	tests := map[string]int{
		"128":       128,
		" 192 ":     192,
		"128,128":   128,
		"320, 320":  320,
		"":          0,
		"fast":      0,
		"0":         0,
		"-64":       0,
		"128kbps":   0,
		"100000000": 0,
	}

	for value, want := range tests {
		assert.Equal(t, want, bitrate(value), value)
	}
}

// TestCleanText covers header values losing control characters, such as a terminal escape, and
// extra spaces, Latin-1 values being read as such, and long values being cut at a rune boundary.
func TestCleanText(t *testing.T) {
	t.Parallel()

	tests := map[string]string{
		"  Groove   Salad ":            "Groove Salad",
		"Ambient\x1b[2J\x1b]0;x\x07":   "Ambient [2J ]0;x",
		"Caf\xe9 del Mar":              "Café del Mar",
		"Latin-1 C1\x9b31m":            "Latin-1 C1 31m",
		"line\r\nbreak\ttab":           "line break tab",
		"C1\u009b31m":                  "C1 31m",
		"\x00\x01":                     "",
		"Björk & Sinéad O'Connor live": "Björk & Sinéad O'Connor live",
	}

	for value, want := range tests {
		assert.Equal(t, want, CleanText(value), value)
	}

	long := CleanText(strings.Repeat("é", maxText))
	assert.LessOrEqual(t, len(long), maxText)
	assert.True(t, utf8.ValidString(long), "the cut keeps whole runes")
	assert.Equal(t, strings.Repeat("é", maxText/2), long)
}
