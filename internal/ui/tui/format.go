// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package tui

import (
	"strconv"
	"strings"

	"github.com/nicholas-fedor/gofi/internal/playback"
)

// Format text, from the album detail and 200x50 boards.
const (
	// bitDepthSuffix follows the bits per sample, as in 16-bit.
	bitDepthSuffix = "-bit"
	// kiloHertz follows the sample rate in thousands of samples per second, as in 44.1 kHz.
	kiloHertz = " kHz"
	// hertzPerKilo converts a sample rate to kHz.
	hertzPerKilo = 1000
)

// formatText describes how a track is encoded, such as "FLAC · 16-bit · 44.1 kHz".
//
// Parameters:
//   - format: the format, with unknown fields at their zero values.
//
// Returns:
//   - string: the known parts joined by separator, or "" when none is known.
func formatText(format playback.Format) string {
	var parts []string

	if format.Codec != "" {
		parts = append(parts, format.Codec)
	}

	if format.BitDepth > 0 {
		parts = append(parts, strconv.Itoa(format.BitDepth)+bitDepthSuffix)
	}

	if format.SampleRate > 0 {
		khz := strconv.FormatFloat(float64(format.SampleRate)/hertzPerKilo, 'f', -1, 64)

		parts = append(parts, khz+kiloHertz)
	}

	return strings.Join(parts, separator)
}
