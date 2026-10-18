// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package albumdetail

import (
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/nicholas-fedor/gofi/internal/playback"
	"github.com/nicholas-fedor/gofi/internal/sources"
	"github.com/nicholas-fedor/gofi/internal/ui/format"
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
func Totals(album *sources.Album, list *List) (int, time.Duration) {
	count := -1

	switch {
	case list.Loaded:
		count = len(list.Tracks)
	case album.Tracks > 0:
		count = album.Tracks
	default:
		// The count stays unknown until the tracks load.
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
// at its zero value, so it shows as unknown. The bitrate is always left out, because the album
// detail board names the encoding without one, and a variable bitrate differs per track.
//
// Parameters:
//   - tracks: the tracks.
//
// Returns:
//   - playback.Format: the shared format without a bitrate, or the zero format when there are
//     no tracks.
func SharedFormat(tracks []sources.Track) playback.Format {
	if len(tracks) == 0 {
		return playback.Format{}
	}

	first := &tracks[0].Format
	shared := playback.Format{Codec: first.Codec, BitDepth: first.BitDepth, SampleRate: first.SampleRate, Bitrate: 0}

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

// footer returns the bottom border text of the album detail: the track count and the album
// length, such as "11 tracks · 63:23".
//
// Parameters:
//   - album: the album.
//   - list: its tracks.
//
// Returns:
//   - string: the known parts, or "" when neither is known.
func footer(album *sources.Album, list *List) string {
	count, length := Totals(album, list)

	total := ""
	if length > 0 {
		total = format.AlbumLength(length)
	}

	return format.Join(trackCount(count), total)
}

// meta returns the meta row of the album detail: the year, the genre, the track count and the
// length in minutes, each left out when unknown.
//
// Parameters:
//   - album: the album.
//   - list: its tracks.
//
// Returns:
//   - string: the known parts, joined by MetaSeparator.
func meta(album *sources.Album, list *List) string {
	count, length := Totals(album, list)
	parts := []string{format.Year(album.Year), album.Genre, trackCount(count), minutes(length)}

	return strings.Join(slices.DeleteFunc(parts, func(part string) bool { return part == "" }), MetaSeparator)
}

// minutes formats an album's length in whole minutes, such as "63 min", a length under a minute
// counting as one.
//
// Parameters:
//   - length: the length, or 0 when unknown.
//
// Returns:
//   - string: the minutes, or "" when the length is unknown.
func minutes(length time.Duration) string {
	if length <= 0 {
		return ""
	}

	return strconv.Itoa(max(int(length.Round(time.Minute)/time.Minute), 1)) + " min"
}

// trackCount formats a track count, such as "1 track" or "11 tracks".
//
// Parameters:
//   - count: the number of tracks, or -1 when unknown.
//
// Returns:
//   - string: the count with its noun, or "" when the count is unknown.
func trackCount(count int) string {
	if count < 0 {
		return ""
	}

	return format.Plural(count, "track")
}
