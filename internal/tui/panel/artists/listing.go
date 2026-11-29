// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package artists

import (
	"slices"

	"github.com/nicholas-fedor/gofi/internal/library/favorites"
	"github.com/nicholas-fedor/gofi/internal/tui/components/artwork"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/layout"
	"github.com/nicholas-fedor/gofi/internal/tui/panel/view"
)

// Focused returns the row under the cursor of the column in focus as the row the shared keys act
// on: an artist, an album or a track.
//
// Returns:
//   - view.Row: the row.
//   - bool: whether the cursor is on a loaded row.
func (s *State) Focused() (view.Row, bool) {
	switch s.focus {
	case paneArtists:
		row := view.RowOf(favorites.KindArtist)
		artist, ok := s.artists.Focused()

		row.Artist = artist

		return row, ok
	case paneAlbums:
		row := view.RowOf(favorites.KindAlbum)
		album, ok := s.albums.Focused()

		row.Album = album

		return row, ok
	case paneTracks:
		if s.trackList.Cursor >= len(s.tracks) {
			return view.Row{}, false
		}

		row := view.RowOf(favorites.KindTrack)

		row.Track = s.tracks[s.trackList.Cursor]

		return row, true
	default:
		return view.Row{}, false
	}
}

// Art returns no art tiles, since the Artists view shows no cover.
//
// Parameters:
//   - _: unused.
//
// Returns:
//   - []artwork.Want: always nil.
func (s *State) Art(layout.Rect) []artwork.Want {
	return nil
}

// Marked appends the keys of the view's rows: its artists, the picked artist's albums and the
// picked album's tracks.
//
// Parameters:
//   - keys: the keys so far.
//
// Returns:
//   - []favorites.Key: keys with the view's.
func (s *State) Marked(keys []favorites.Key) []favorites.Key {
	for artist := range s.artists.All() {
		keys = append(keys, favorites.ArtistKey(&artist))
	}

	return view.TrackKeys(view.AlbumKeys(keys, s.albums.All()), slices.Values(s.tracks))
}

// Menu reports whether the source menu shows.
//
// Returns:
//   - bool: whether the source menu shows.
func (s *State) Menu() bool {
	return s.pickers.Menu()
}

// Typing reports whether a field of the view has the focus, which the Artists view never has, since
// it shows no field.
//
// Returns:
//   - bool: always false.
func (s *State) Typing() bool {
	return false
}
