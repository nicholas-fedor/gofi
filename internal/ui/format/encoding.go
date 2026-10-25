// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package format

import (
	"strconv"
	"strings"

	"github.com/nicholas-fedor/gofi/internal/audio"
	"github.com/nicholas-fedor/gofi/internal/media"
	"github.com/nicholas-fedor/gofi/internal/playback"
)

// Format text, from the album detail, Now playing, Radio and 200x50 boards.
const (
	// bitDepthSuffix follows the bits per sample, as in 16-bit.
	bitDepthSuffix = "-bit"
	// kiloHertz follows the sample rate in thousands of samples per second, as in 44.1 kHz.
	kiloHertz = " kHz"
	// hertzPerKilo converts a sample rate to kHz.
	hertzPerKilo = 1000
	// kbpsSuffix follows the bitrate in kilobits per second, as in 1,011 kbps.
	kbpsSuffix = " kbps"
	// VariableMark comes before a bitrate that follows the music, which is only approximate.
	VariableMark = "~"
	// icyLabel ends a stream's format line when the stream sends ICY metadata.
	icyLabel = "ICY"
	// Separator joins the parts of a line of details, such as the parts of a format, or an
	// artist and an album.
	Separator = " · "
)

// Encoding describes how a track is encoded, such as "FLAC · 16-bit · 44.1 kHz · 1,011 kbps".
//
// Parameters:
//   - encoding: the format, with unknown fields at their zero values.
//
// Returns:
//   - string: the known parts joined by separator, or "" when none is known.
func Encoding(encoding media.Format) string {
	return strings.Join(formatParts(encoding, ""), Separator)
}

// StreamEncoding describes how a live stream is encoded, as the radio player's format line
// shows it, such as "MP3 · 128 kbps · ICY". A variable bitrate shows as approximate, as in
// ~900 kbps.
//
// Parameters:
//   - stream: what the stream said about itself.
//
// Returns:
//   - string: the known parts joined by separator, with ICY last when the stream sends ICY
//     metadata, or "" when none is known.
func StreamEncoding(stream *playback.Stream) string {
	mark := ""
	if stream.Variable {
		mark = VariableMark
	}

	parts := formatParts(stream.Format, mark)
	if stream.ICY {
		parts = append(parts, icyLabel)
	}

	return strings.Join(parts, Separator)
}

// Output describes an audio output, such as ALSA default · 44.1 kHz · float32. An output that
// cannot tell its backend shows its rate and format alone.
//
// Parameters:
//   - device: what the output plays through.
//
// Returns:
//   - string: the known parts joined by [Separator], or "" for the zero device.
func Output(device audio.Device) string {
	return Join(device.Backend, Rate(device.SampleRate), device.Format)
}

// Kbps formats a bitrate with a thousands separator, such as 1,011 kbps.
//
// Parameters:
//   - kbps: the bitrate in kilobits per second.
//   - mark: what comes before the number, such as VariableMark, or "".
//
// Returns:
//   - string: the bitrate, or "" when it is not positive.
func Kbps(kbps int, mark string) string {
	if kbps <= 0 {
		return ""
	}

	return mark + Thousands(kbps) + kbpsSuffix
}

// Rate formats a sample rate in kHz, such as 44.1 kHz.
//
// Parameters:
//   - rate: the sample rate in samples per second.
//
// Returns:
//   - string: the rate, or "" when it is not positive.
func Rate(rate int) string {
	if rate <= 0 {
		return ""
	}

	return strconv.FormatFloat(float64(rate)/hertzPerKilo, 'f', -1, 64) + kiloHertz
}

// Codec returns a codec label as the boards show it. Labels arrive in upper case, which
// suits the codecs named by initials, such as MP3 and FLAC, while the codecs named by a word,
// such as Vorbis, show capitalized.
//
// Parameters:
//   - label: the codec label, such as MP3 or VORBIS, in any case.
//
// Returns:
//   - string: the label for display.
func Codec(label string) string {
	switch strings.ToUpper(label) {
	case "VORBIS":
		return "Vorbis"
	case "OPUS":
		return "Opus"
	default:
		return label
	}
}

// formatParts returns the known parts of a format, in display order: the codec, the bit depth,
// the sample rate and the bitrate.
//
// Parameters:
//   - encoding: the format, with unknown fields at their zero values.
//   - mark: what comes before the bitrate, such as VariableMark, or "".
//
// Returns:
//   - []string: the parts.
func formatParts(encoding media.Format, mark string) []string {
	var parts []string

	if encoding.Codec != "" {
		parts = append(parts, Codec(encoding.Codec))
	}

	if encoding.BitDepth > 0 {
		parts = append(parts, strconv.Itoa(encoding.BitDepth)+bitDepthSuffix)
	}

	if rate := Rate(encoding.SampleRate); rate != "" {
		parts = append(parts, rate)
	}

	if kbps := Kbps(encoding.Bitrate, mark); kbps != "" {
		parts = append(parts, kbps)
	}

	return parts
}
