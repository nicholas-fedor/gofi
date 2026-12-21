// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package detail

import (
	"github.com/nicholas-fedor/gofi/internal/audio"
	"github.com/nicholas-fedor/gofi/internal/catalog"
)

// MetaSeparator joins the parts of a detail's meta row, which the board spaces wider than the
// footer.
const MetaSeparator = "  ·  "

// SharedFormat returns the encoding a detail's tracks share.
//
// A field the tracks differ in is left at its zero value, so it shows as unknown. The bitrate is
// always left out, since the board of the album detail shows the encoding without one, and a
// variable bitrate differs per track.
//
// Parameters:
//   - tracks: the tracks.
//
// Returns:
//   - audio.Format: the shared format with no bitrate, or the zero format when there are no tracks.
func SharedFormat(tracks []catalog.Track) audio.Format {
	if len(tracks) == 0 {
		return audio.Format{}
	}

	first := &tracks[0].Format
	shared := audio.Format{Codec: first.Codec, BitDepth: first.BitDepth, SampleRate: first.SampleRate, Bitrate: 0}

	for i := range tracks[1:] {
		encoding := &tracks[i+1].Format

		if encoding.Codec != shared.Codec {
			shared.Codec = ""
		}

		if encoding.BitDepth != shared.BitDepth {
			shared.BitDepth = 0
		}

		if encoding.SampleRate != shared.SampleRate {
			shared.SampleRate = 0
		}
	}

	return shared
}
