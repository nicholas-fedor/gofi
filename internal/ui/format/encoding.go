// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package format

import (
	"strconv"
	"strings"
)

// Format text, from the album detail, Now playing, Radio and 200x50 boards.
const (
	// kiloHertz follows the sample rate in thousands of samples per second, as in 44.1 kHz.
	kiloHertz = " kHz"
	// hertzPerKilo converts a sample rate to kHz.
	hertzPerKilo = 1000
	// kbpsSuffix follows the bitrate in kilobits per second, as in 1,011 kbps.
	kbpsSuffix = " kbps"
	// VariableMark comes before a bitrate that follows the music, which is only approximate.
	VariableMark = "~"
	// Separator joins the parts of a line of details, such as the parts of a format, or an
	// artist and an album.
	Separator = " · "
)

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
