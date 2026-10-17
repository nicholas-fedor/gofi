// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package tui

import (
	"github.com/nicholas-fedor/gofi/internal/library/favorites"
	searchview "github.com/nicholas-fedor/gofi/internal/ui/tui/view/search"
)

// searchRow returns the match under the Search view's cursor as the row the favorite and add to
// playlist keys act on: an artist, an album or a track. A playlist is no such row.
//
// Parameters:
//   - state: the Search view.
//
// Returns:
//   - actionRow: the row.
//   - bool: whether the cursor is on an artist, an album or a track.
func searchRow(state *searchview.State) (actionRow, bool) {
	if artist, ok := state.FocusedArtist(); ok {
		row := rowOf(favorites.KindArtist)

		row.artist = artist

		return row, true
	}

	if album, ok := state.FocusedAlbum(); ok {
		row := rowOf(favorites.KindAlbum)

		row.album = album

		return row, true
	}

	if track, ok := state.FocusedTrack(); ok {
		row := rowOf(favorites.KindTrack)

		row.track = track

		return row, true
	}

	return actionRow{}, false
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
	if !vw.search.Showing() {
		return keys
	}

	for album := range vw.search.Albums() {
		keys = append(keys, albumMark(&album))
	}

	for track := range vw.search.Tracks() {
		keys = append(keys, trackMark(track.Source, track.Ref))
	}

	return keys
}
