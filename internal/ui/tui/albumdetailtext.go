// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package tui

import (
	"fmt"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/nicholas-fedor/gofi/internal/playback"
	"github.com/nicholas-fedor/gofi/internal/sources"
	"github.com/nicholas-fedor/gofi/internal/ui/format"
)

// discSeparator joins a track's disc and number on an album of several discs, such as 2-6.
const discSeparator = "-"

// detailMeta returns the meta row: the year, the genre, the track count and the length in
// minutes, each left out when unknown, or a playlist's track or video count and length in hours
// and minutes.
//
// Parameters:
//   - detail: the view's state.
//
// Returns:
//   - string: the known parts, joined by detailMetaSeparator.
func detailMeta(detail *albumDetailState) string {
	count, length := detailTotals(detail)

	var parts []string

	switch {
	case detail.builtin() != "":
		return builtinMeta(detail)
	case detail.playlist:
		parts = []string{playlistCount(detail.album.Source, count), playlistLength(length)}
	default:
		parts = []string{yearText(detail.album.Year), detail.album.Genre, detailCount(count), detailMinutes(length)}
	}

	return strings.Join(slices.DeleteFunc(parts, func(part string) bool { return part == "" }), detailMetaSeparator)
}

// detailMinutes formats an album's length in whole minutes, such as "63 min", a length under a
// minute counting as one.
//
// Parameters:
//   - length: the length, or 0 when unknown.
//
// Returns:
//   - string: the minutes, or "" when the length is unknown.
func detailMinutes(length time.Duration) string {
	if length <= 0 {
		return ""
	}

	return strconv.Itoa(max(int(length.Round(time.Minute)/time.Minute), 1)) + " min"
}

// detailFooter returns the bottom border text: the track count and the album length, such as
// "11 tracks · 63:23".
//
// Parameters:
//   - detail: the view's state.
//
// Returns:
//   - string: the known parts, or "" when neither is known.
func detailFooter(detail *albumDetailState) string {
	count, length := detailTotals(detail)

	total := ""
	if length > 0 {
		total = albumLength(length)
	}

	return joinDetails(detailCount(count), total)
}

// detailTotals returns the album's track count and length. The count is the number of loaded
// tracks, or the album's own count until they load. The length is the album's own, or the sum
// of the loaded tracks when the source does not report it.
//
// Parameters:
//   - detail: the view's state.
//
// Returns:
//   - int: the track count, or -1 when unknown.
//   - [time.Duration]: the length, or 0 when unknown.
func detailTotals(detail *albumDetailState) (int, time.Duration) {
	count := -1

	switch {
	case detail.loaded:
		count = len(detail.tracks)
	case detail.album.Tracks > 0:
		count = detail.album.Tracks
	default:
		// The count stays unknown until the tracks load.
	}

	length := detail.album.Duration
	if length <= 0 {
		for i := range detail.tracks {
			length += detail.tracks[i].Duration
		}
	}

	return count, length
}

// detailCount formats a track count, such as "1 track" or "11 tracks".
//
// Parameters:
//   - count: the number of tracks, or -1 when unknown.
//
// Returns:
//   - string: the count with its noun, or "" when the count is unknown.
func detailCount(count int) string {
	if count < 0 {
		return ""
	}

	return format.Plural(count, "track")
}

// detailNumbers returns the numbers the tracks of an album show, in album order: each track's
// number on its disc, with the disc before it when the album has several, such as 2-6. On an
// album of several discs where a disc holds ten tracks or more, every number is padded with zeros
// to the width of the album's widest, as in 1-01 to 1-12 and then 2-01, so the numbers line up.
// An album of one disc keeps its numbers as they are. A track whose number is not known shows its
// position on the album.
//
// Parameters:
//   - tracks: the album's tracks.
//
// Returns:
//   - []string: one number per track.
func detailNumbers(tracks []sources.Track) []string {
	discs := slices.ContainsFunc(tracks, func(track sources.Track) bool { return track.Disc > 1 })
	digits := 1

	if discs {
		digits = numberDigits(tracks)
	}

	numbers := make([]string, 0, len(tracks))

	for i := range tracks {
		track := &tracks[i]

		switch {
		case track.Number <= 0:
			numbers = append(numbers, strconv.Itoa(i+1))
		case discs:
			number := fmt.Sprintf("%0*d", digits, track.Number)

			numbers = append(numbers, strconv.Itoa(max(track.Disc, 1))+discSeparator+number)
		default:
			numbers = append(numbers, strconv.Itoa(track.Number))
		}
	}

	return numbers
}

// numberDigits returns how many digits the widest track number of an album takes, such as 2 for
// an album whose longest disc holds twelve tracks.
//
// Parameters:
//   - tracks: the album's tracks.
//
// Returns:
//   - int: the digits, at least 1.
func numberDigits(tracks []sources.Track) int {
	widest := 0
	for i := range tracks {
		widest = max(widest, tracks[i].Number)
	}

	return len(strconv.Itoa(max(widest, 1)))
}

// sharedFormat returns the encoding an album's tracks share. A field the tracks differ in is
// left at its zero value, so it shows as unknown. The bitrate is always left out, because the
// album detail board names the encoding without one, and a variable bitrate differs per track.
//
// Parameters:
//   - tracks: the album's tracks.
//
// Returns:
//   - playback.Format: the shared format without a bitrate, or the zero format when there are
//     no tracks.
func sharedFormat(tracks []sources.Track) playback.Format {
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
