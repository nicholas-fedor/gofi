// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package tui

import (
	"github.com/nicholas-fedor/gofi/internal/library/favorites"
)

// actionRow returns the match under the Search view's cursor as the row the favorite and add to
// playlist keys act on: an artist, an album or a track. A playlist is no such row.
//
// Returns:
//   - actionRow: the row.
//   - bool: whether the cursor is on an artist, an album or a track.
func (s *searchState) actionRow() (actionRow, bool) {
	line, ok := s.selected()
	if !ok || line.what != lineItem {
		return actionRow{}, false
	}

	results := &s.groups[line.group].results

	switch line.kind {
	case kindArtist:
		row := rowOf(favorites.KindArtist)

		row.artist = results.Artists[line.index]

		return row, true
	case kindAlbum:
		row := rowOf(favorites.KindAlbum)

		row.album = results.Albums[line.index]

		return row, true
	case kindTrack:
		row := rowOf(favorites.KindTrack)

		row.track = results.Tracks[line.index]

		return row, true
	default:
		return actionRow{}, false
	}
}

// searchKeys appends the keys of the albums and tracks the Search view's results hold while it
// shows, which it marks.
//
// Parameters:
//   - keys: the keys so far.
//
// Returns:
//   - []favorites.Key: keys with the results'.
func (vw *view) searchKeys(keys []favorites.Key) []favorites.Key {
	if !vw.searching || vw.search == nil {
		return keys
	}

	for i := range vw.search.groups {
		results := &vw.search.groups[i].results

		for j := range results.Albums {
			keys = append(keys, albumMark(&results.Albums[j]))
		}

		for j := range results.Tracks {
			keys = append(keys, trackMark(results.Tracks[j].Source, results.Tracks[j].Ref))
		}
	}

	return keys
}

// searchFavorite reports whether a match of the Search view is a favorite it marks: an album or
// a track, as the marks last answered.
//
// Parameters:
//   - state: the search the match belongs to.
//   - line: the match's line.
//   - marks: the marks.
//
// Returns:
//   - bool: whether the match is a favorite album or track.
func searchFavorite(state *searchState, line *searchLine, marks *favoriteMarks) bool {
	results := &state.groups[line.group].results

	switch line.kind {
	case kindAlbum:
		return marks.is(albumMark(&results.Albums[line.index]))
	case kindTrack:
		return marks.track(&results.Tracks[line.index])
	case kindArtist, kindPlaylist:
		return false
	default:
		return false
	}
}
