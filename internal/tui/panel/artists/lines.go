// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package artists

import (
	"github.com/nicholas-fedor/gofi/internal/catalog"
	"github.com/nicholas-fedor/gofi/internal/format"
	"github.com/nicholas-fedor/gofi/internal/playback/queue"
	"github.com/nicholas-fedor/gofi/internal/tui/components/list"
	"github.com/nicholas-fedor/gofi/internal/tui/panel/artists/column"
	"github.com/nicholas-fedor/gofi/internal/tui/panel/view"
)

// albumLines returns the count and the visible lines of the Albums column. It shows nothing
// until an artist is picked, with a count of 0 for a source without artists. Then it shows the
// picked artist's albums as far as they have loaded.
//
// Parameters:
//   - first: the first visible row.
//   - visible: how many rows fit.
//
// Returns:
//   - string: the count of the artist's albums, "0" for a source without artists, or "".
//   - []column.Line: the lines.
func (s *State) albumLines(first, visible int) (string, []column.Line) {
	if s.artist.ref == "" {
		return s.emptyCount(), nil
	}

	return s.albums.Count(), list.Lines(s.albums, first, visible, func(album *catalog.Album) column.Line {
		cells := []string{album.Title, format.Year(album.Year)}

		return column.Line{Cells: cells, Gap: column.GapNone, Playing: false, Pending: false, Favorite: false}
	}, &column.ListGaps)
}

// artistLines returns the visible lines of the Artists column: a note when the source cannot
// list its artists or has none, and otherwise the artists as far as they have loaded.
//
// Parameters:
//   - first: the first visible row.
//   - visible: how many rows fit.
//
// Returns:
//   - []column.Line: the lines.
func (s *State) artistLines(first, visible int) []column.Line {
	switch {
	case s.unlisted():
		return []column.Line{column.GapLine(column.GapUnlisted)}
	case s.artists.Gen() == 0:
		return nil
	case s.noArtists():
		return []column.Line{column.GapLine(column.GapEmpty)}
	default:
		return list.Lines(s.artists, first, visible, func(artist *catalog.Artist) column.Line {
			return column.Line{
				Cells: []string{artist.Name}, Gap: column.GapNone, Playing: false, Pending: false, Favorite: false,
			}
		}, &column.ListGaps)
	}
}

// noArtists reports whether the listed source has loaded its artists and has none.
//
// Returns:
//   - bool: whether the artist listing is known to be empty.
func (s *State) noArtists() bool {
	if s.artists.Gen() == 0 || s.unlisted() {
		return false
	}

	length, more := s.artists.Length()

	return length == 0 && !more
}

// emptyCount returns the count the Albums and Tracks headers show while nothing is picked in the
// column left of them. For a source without artists it is 0, and every header then shows the
// count of its column. Otherwise it is nothing.
//
// Returns:
//   - string: "0" or "".
func (s *State) emptyCount() string {
	if s.noArtists() {
		return "0"
	}

	return ""
}

// trackLines returns the count and the visible lines of the Tracks column. It shows nothing
// until an album is picked, with a count of 0 for a source without artists. It shows a note
// while the album's tracks load or when they failed to, and then the tracks.
//
// Parameters:
//   - first: the first visible row.
//   - rows: how many rows fit.
//   - numbers: the number each track shows, as [caption.TrackNumbers] gives them for the album.
//   - playing: the current item, or the zero item, which marks the playing track.
//
// Returns:
//   - string: the count of the album's tracks, "0" for a source without artists, or "".
//   - []column.Line: the lines.
func (s *State) trackLines(first, rows int, numbers []string, playing *queue.Item) (string, []column.Line) {
	switch {
	case s.album.ref == "":
		return s.emptyCount(), nil
	case !s.tracksDone:
		return "", []column.Line{column.GapLine(column.GapLoading)}
	case s.tracksErr != nil:
		return "", []column.Line{column.GapLine(column.GapFailed)}
	default:
		// The tracks have loaded.
	}

	lines := make([]column.Line, 0, max(min(rows, len(s.tracks)-first), 0))

	for i := first; i < first+rows && i < len(s.tracks); i++ {
		lines = append(lines, column.TrackLine(numbers[i], &s.tracks[i], playing))
	}

	return format.Thousands(len(s.tracks)), lines
}

// favored reports whether the row at a place of a column is a favorite.
//
// Parameters:
//   - pane: the column.
//   - at: the row's place in the column's listing.
//   - favs: which rows are favorites.
//
// Returns:
//   - bool: whether it is, false for a row not loaded.
func (s *State) favored(pane pane, at int, favs view.Marks) bool {
	switch pane {
	case paneArtists:
		artist, ok := s.artists.Row(at)

		return ok && favs.Artist(&artist)
	case paneAlbums:
		album, ok := s.albums.Row(at)

		return ok && favs.Album(&album)
	case paneTracks:
		return at < len(s.tracks) && favs.Track(&s.tracks[at])
	default:
		return false
	}
}

// markLines marks the lines of a column that are favorites: the artists, the albums or the
// tracks of the column, from its first visible row.
//
// Parameters:
//   - pane: the column.
//   - col: the column as drawn, whose lines it marks.
//   - favs: which rows are favorites.
func (s *State) markLines(pane pane, col *column.Column, favs view.Marks) {
	for i := range col.Lines {
		line := &col.Lines[i]
		if line.Gap == column.GapNone && !line.Pending {
			line.Favorite = s.favored(pane, col.First+i, favs)
		}
	}
}
