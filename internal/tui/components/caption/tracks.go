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

// Marks of a playlist the user cannot change, from the Navidrome and Plex boards of the Playlists
// view.
const (
	// markReadOnly marks a playlist whose source refuses the user's changes.
	markReadOnly = "read-only"
	// markSmart marks a playlist its source fills by rules of its own.
	markSmart = "smart"
)

// Copy for a track's place on its album, from the Now playing view's 120x36 board.
const (
	// placeDisc comes before a track's disc on an album of several discs, as in disc 2.
	placeDisc = "disc "
	// placeTrack comes before a track's number on its disc, as in track 6.
	placeTrack = "track "
	// placeOf comes between a track's number and its disc's track count, as in track 6 of 11.
	placeOf = " of "
)

// TrackPlace describes a track's place on its album, such as track 6 of 11. On an album of several
// discs the disc comes first, as in disc 2 · track 3 of 9, the way the album detail numbers such
// a track 2-3. The count is left out while it is not known, as in track 6.
//
// Parameters:
//   - disc: the track's disc, or 0 when it is not known.
//   - number: the track's number on its disc, or 0 when it is not known.
//   - count: how many tracks the disc holds, or 0 when it is not known.
//
// Returns:
//   - string: the place, or "" when the disc and the number are both unknown.
func TrackPlace(disc, number, count int) string {
	discPart, trackPart := "", ""

	if disc > 0 {
		discPart = placeDisc + strconv.Itoa(disc)
	}

	if number > 0 {
		trackPart = placeTrack + strconv.Itoa(number)

		if count > 0 {
			trackPart += placeOf + strconv.Itoa(count)
		}
	}

	return format.Join(discPart, trackPart)
}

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

// PlaylistMark returns the mark a playlist shows after its title when the user cannot change it.
//
// A smart playlist reads smart even where its source also refuses changes, since its rules
// decide its entries.
//
// Parameters:
//   - playlist: the playlist.
//
// Returns:
//   - string: smart, read-only, or "" for a playlist the user can change.
func PlaylistMark(playlist *catalog.Playlist) string {
	switch {
	case playlist.Smart:
		return markSmart
	case playlist.ReadOnly:
		return markReadOnly
	default:
		return ""
	}
}
