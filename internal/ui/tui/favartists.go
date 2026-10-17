// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package tui

import "github.com/nicholas-fedor/gofi/internal/library/favorites"

// favored reports whether the row at a place of an Artists view column is a favorite.
//
// Parameters:
//   - pane: the column.
//   - at: the row's place in the column's listing.
//   - marks: which rows are favorites.
//
// Returns:
//   - bool: whether it is, false for a row not loaded.
func (s *artistsState) favored(pane artistsPane, at int, marks *favoriteMarks) bool {
	switch pane {
	case artistsPaneArtists:
		artist, ok := s.artists.Row(at)

		return ok && marks.is(artistMark(&artist))
	case artistsPaneAlbums:
		album, ok := s.albums.Row(at)

		return ok && marks.is(albumMark(&album))
	case artistsPaneTracks:
		return at < len(s.tracks) && marks.track(&s.tracks[at])
	default:
		return false
	}
}

// favoriteKeys appends the keys of the Artists view's rows: its artists, the picked artist's
// albums and the picked album's tracks.
//
// Parameters:
//   - keys: the keys so far.
//
// Returns:
//   - []favorites.Key: keys with the view's.
func (s *artistsState) favoriteKeys(keys []favorites.Key) []favorites.Key {
	for artist := range s.artists.All() {
		keys = append(keys, artistMark(&artist))
	}

	for album := range s.albums.All() {
		keys = append(keys, albumMark(&album))
	}

	for i := range s.tracks {
		keys = append(keys, trackMark(s.tracks[i].Source, s.tracks[i].Ref))
	}

	return keys
}

// markLines marks the lines of an Artists view column that are favorites: the artists, the
// albums or the tracks of the column, from its first visible row.
//
// Parameters:
//   - pane: the column.
//   - col: the column as drawn, whose lines it marks.
//   - marks: which rows are favorites.
func (s *artistsState) markLines(pane artistsPane, col *artistsColumn, marks *favoriteMarks) {
	for i := range col.lines {
		line := &col.lines[i]
		if line.gap == artistsNoGap && !line.pending {
			line.favorite = s.favored(pane, col.first+i, marks)
		}
	}
}
