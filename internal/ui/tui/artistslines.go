// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package tui

import (
	"github.com/nicholas-fedor/gofi/internal/playback"
	"github.com/nicholas-fedor/gofi/internal/sources"
	"github.com/nicholas-fedor/gofi/internal/ui/format"
)

// albumLines returns the count and the visible lines of the Albums column: nothing until an
// artist is picked, with a count of 0 for a source without artists, and then the picked
// artist's albums as far as they have loaded.
//
// Parameters:
//   - first: the first visible row.
//   - visible: how many rows fit.
//
// Returns:
//   - string: the count of the artist's albums, "0" for a source without artists, or "".
//   - []artistsLine: the lines.
func (s *artistsState) albumLines(first, visible int) (string, []artistsLine) {
	if s.artist.ref == "" {
		return s.emptyCount(), nil
	}

	return countText(s.albums), artistsWindowLines(s.albums, first, visible, func(album *sources.Album) artistsLine {
		cells := []string{album.Title, yearText(album.Year)}

		return artistsLine{cells: cells, gap: artistsNoGap, playing: false, pending: false, favorite: false}
	})
}

// artistLines returns the visible lines of the Artists column: a note when the source cannot
// list its artists or has none, and otherwise the artists as far as they have loaded.
//
// Parameters:
//   - first: the first visible row.
//   - visible: how many rows fit.
//
// Returns:
//   - []artistsLine: the lines.
func (s *artistsState) artistLines(first, visible int) []artistsLine {
	switch {
	case s.unlisted():
		return []artistsLine{artistsGapLine(artistsGapUnlisted)}
	case s.gen == 0:
		return nil
	case s.noArtists():
		return []artistsLine{artistsGapLine(artistsGapEmpty)}
	default:
		return artistsWindowLines(s.artists, first, visible, func(artist *sources.Artist) artistsLine {
			return artistsLine{
				cells: []string{artist.Name}, gap: artistsNoGap, playing: false, pending: false, favorite: false,
			}
		})
	}
}

// noArtists reports whether the listed source has loaded its artists and has none.
//
// Returns:
//   - bool: whether the artist listing is known to be empty.
func (s *artistsState) noArtists() bool {
	if s.gen == 0 || s.unlisted() {
		return false
	}

	length, more := s.artists.Length()

	return length == 0 && !more
}

// emptyCount returns the count the Albums and Tracks headers show while nothing is picked in the
// column left of them: 0 for a source without artists, so every header counts its column, and
// nothing otherwise.
//
// Returns:
//   - string: "0" or "".
func (s *artistsState) emptyCount() string {
	if s.noArtists() {
		return "0"
	}

	return ""
}

// trackLines returns the count and the visible lines of the Tracks column: nothing until an
// album is picked, with a count of 0 for a source without artists, a note while its tracks load
// or when they failed to, and then its tracks.
//
// Parameters:
//   - first: the first visible row.
//   - rows: how many rows fit.
//   - numbers: the number each track shows, as detailNumbers gives them for the album.
//   - playing: the current item, or the zero item, which marks the playing track.
//
// Returns:
//   - string: the count of the album's tracks, "0" for a source without artists, or "".
//   - []artistsLine: the lines.
func (s *artistsState) trackLines(first, rows int, numbers []string, playing *playback.Item) (string, []artistsLine) {
	switch {
	case s.album.ref == "":
		return s.emptyCount(), nil
	case !s.tracksDone:
		return "", []artistsLine{artistsGapLine(artistsGapLoading)}
	case s.tracksErr != nil:
		return "", []artistsLine{artistsGapLine(artistsGapFailed)}
	default:
		// The tracks have loaded.
	}

	lines := make([]artistsLine, 0, max(min(rows, len(s.tracks)-first), 0))

	for i := first; i < first+rows && i < len(s.tracks); i++ {
		lines = append(lines, artistsTrackLine(numbers[i], &s.tracks[i], playing))
	}

	return format.Thousands(len(s.tracks)), lines
}
