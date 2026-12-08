// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package caption

import (
	"strconv"
	"strings"

	"github.com/nicholas-fedor/gofi/internal/audio"
	"github.com/nicholas-fedor/gofi/internal/audio/output"
	"github.com/nicholas-fedor/gofi/internal/format"
)

// Encoding text, from the album detail, Now playing and Radio boards.
const (
	// bitDepthSuffix follows the bits per sample, as in 16-bit.
	bitDepthSuffix = "-bit"
	// icyLabel ends a stream's format line when the stream sends ICY metadata.
	icyLabel = "ICY"
)

// Encoding describes how a track is encoded, such as "FLAC · 16-bit · 44.1 kHz · 1,011 kbps".
//
// Parameters:
//   - encoding: the format, with unknown fields at their zero values.
//
// Returns:
//   - string: the known parts joined by [format.Separator], or "" when none is known.
func Encoding(encoding audio.Format) string {
	return strings.Join(formatParts(encoding, ""), format.Separator)
}

// Output describes an audio output, such as ALSA default · 44.1 kHz · float32. An output that
// cannot determine its backend shows its rate and format alone.
//
// Parameters:
//   - device: what the output plays through.
//
// Returns:
//   - string: the known parts joined by [format.Separator], or "" for the zero device.
func Output(device output.Device) string {
	return format.Join(device.Backend, format.Rate(device.SampleRate), device.Format)
}

// StreamEncoding describes how a live stream is encoded, as the radio player's format line
// shows it, such as "MP3 · 128 kbps · ICY". A variable bitrate shows as approximate, as in
// ~900 kbps.
//
// Parameters:
//   - stream: what the stream said about itself.
//
// Returns:
//   - string: the known parts joined by [format.Separator] with ICY last when the stream sends
//     ICY metadata, or "" when none is known.
func StreamEncoding(stream *audio.Live) string {
	mark := ""
	if stream.Variable {
		mark = format.VariableMark
	}

	parts := formatParts(stream.Format, mark)
	if stream.ICY {
		parts = append(parts, icyLabel)
	}

	return strings.Join(parts, format.Separator)
}

// formatParts returns the known parts of a format, in display order: the codec, the bit depth,
// the sample rate and the bitrate.
//
// Parameters:
//   - encoding: the format, with unknown fields at their zero values.
//   - mark: what comes before the bitrate, such as [format.VariableMark], or "".
//
// Returns:
//   - []string: the parts.
func formatParts(encoding audio.Format, mark string) []string {
	var parts []string

	if encoding.Codec != "" {
		parts = append(parts, format.Codec(encoding.Codec))
	}

	if encoding.BitDepth > 0 {
		parts = append(parts, strconv.Itoa(encoding.BitDepth)+bitDepthSuffix)
	}

	if rate := format.Rate(encoding.SampleRate); rate != "" {
		parts = append(parts, rate)
	}

	if kbps := format.Kbps(encoding.Bitrate, mark); kbps != "" {
		parts = append(parts, kbps)
	}

	return parts
}
