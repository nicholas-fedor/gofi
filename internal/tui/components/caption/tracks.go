// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package caption

import (
	"fmt"
	"slices"
	"strconv"

	"github.com/nicholas-fedor/gofi/internal/accounts"
	"github.com/nicholas-fedor/gofi/internal/catalog"
	"github.com/nicholas-fedor/gofi/internal/format"
)

// discSeparator joins a track's disc and number on an album of several discs, such as 2-6.
const discSeparator = "-"

// videoNoun counts a playlist's videos, as in 412 videos.
const videoNoun = "video"

// TrackNumbers returns the numbers the tracks of an album show, in album order. Each is the
// track's number on its disc. When the album has several discs, the disc comes before it, such
// as 2-6. On an album of several discs where a disc holds ten tracks or more, every number is
// padded with zeros to the width of the album's widest. The numbers then line up, as in 1-01 to
// 1-12 and then 2-01. An album of one disc keeps its numbers as they are. A track whose number
// is not known shows its position on the album.
//
// Parameters:
//   - tracks: the album's tracks.
//
// Returns:
//   - []string: one number per track.
func TrackNumbers(tracks []catalog.Track) []string {
	discs := slices.ContainsFunc(tracks, func(track catalog.Track) bool { return track.Disc > 1 })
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
func numberDigits(tracks []catalog.Track) int {
	widest := 0
	for i := range tracks {
		widest = max(widest, tracks[i].Number)
	}

	return len(strconv.Itoa(max(widest, 1)))
}

// PlaylistCount describes how many tracks or videos a playlist holds. A playlist of a source
// whose kind plays videos reads such as 1 video or 412 videos. Any other reads such as 42 tracks.
//
// Parameters:
//   - key: the key of the playlist's source.
//   - count: the number of tracks or videos, or 0 or less when unknown.
//   - kinds: declares which kinds of source play videos, or nil to declare none.
//
// Returns:
//   - string: the count with its noun, or "" when the count is unknown.
func PlaylistCount(key string, count int, kinds accounts.Declarer) string {
	if count <= 0 {
		return ""
	}

	if accounts.DeclarationOf(key, kinds).PlaysVideos {
		return format.Plural(count, videoNoun)
	}

	return format.Tracks(count)
}
