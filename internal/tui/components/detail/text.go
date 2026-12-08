// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package detail

import (
	"time"

	"github.com/nicholas-fedor/gofi/internal/audio"
	"github.com/nicholas-fedor/gofi/internal/catalog"
)

// MetaSeparator joins the parts of a detail's meta row, which the board spaces wider than the
// footer.
const MetaSeparator = "  ·  "

// Totals returns the track count and the length of an album, or of a playlist shown as one. The
// count is the number of loaded tracks, or the album's own count until they load. The length is
// the album's own, or the sum of the loaded tracks when the source does not report it.
//
// Parameters:
//   - album: the album.
//   - list: its tracks.
//
// Returns:
//   - int: the track count, or -1 when unknown.
//   - [time.Duration]: the length, or 0 when unknown.
func Totals(album *catalog.Album, list *List) (int, time.Duration) {
	count := -1

	switch {
	case list.Loaded:
		count = len(list.Tracks)
	case album.Tracks > 0:
		count = album.Tracks
	default:
		// The count is unknown until the tracks load.
	}

	length := album.Duration
	if length <= 0 {
		for i := range list.Tracks {
			length += list.Tracks[i].Duration
		}
	}

	return count, length
}

// SharedFormat returns the encoding a detail's tracks share. A field the tracks differ in is left
// at its zero value, so it shows as unknown. The bitrate is always left out. The board of the
// album detail shows the encoding without one, and a variable bitrate differs per track.
//
// Parameters:
//   - tracks: the tracks.
//
// Returns:
//   - audio.Format: the shared format without a bitrate, or the zero format when there are
//     no tracks.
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
