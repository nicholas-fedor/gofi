// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package fixture

import (
	"time"

	"github.com/nicholas-fedor/gofi/internal/audio/flactest"
)

const (
	// flacRate is the sample rate of a FLAC fixture.
	flacRate = 8000
	// flacBlock is how many samples one frame of a FLAC fixture has except the last frame.
	flacBlock = 4096
	// FLACType is the media type of a FLAC file.
	FLACType = "audio/flac"
)

// FLACFile returns a silent mono FLAC file that plays for a set length and has no seek table. A
// server's song in such a file cannot be opened partway through by byte ranges.
//
// Parameters:
//   - length: how long the file plays.
//
// Returns:
//   - []byte: the file.
func FLACFile(length time.Duration) []byte {
	made := flactest.File{
		Sample: nil, Metadata: nil, Rate: flacRate, Channels: 1, BlockSize: flacBlock,
		Samples: frameCount(length, flacRate),
	}

	file, _ := made.Encode()

	return file
}
