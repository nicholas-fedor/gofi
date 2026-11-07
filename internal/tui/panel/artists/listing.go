// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package artists

import (
	"iter"
	"slices"

	"github.com/nicholas-fedor/gofi/internal/catalog"
	"github.com/nicholas-fedor/gofi/internal/library/favorites"
	"github.com/nicholas-fedor/gofi/internal/tui/components/artwork"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/layout"
	"github.com/nicholas-fedor/gofi/internal/tui/panel"
)

// Albums returns the albums of the picked artist that have loaded.
//
// Returns:
//   - [iter.Seq][catalog.Album]: the albums, in the Albums column's order.
func (s *State) Albums() iter.Seq[catalog.Album] {
	return s.albums.All()
}

// Artists returns the artists of the listed source that have loaded.
//
// Returns:
//   - [iter.Seq][catalog.Artist]: the artists, sorted by name.
func (s *State) Artists() iter.Seq[catalog.Artist] {
	return s.artists.All()
}

// Cursor returns where the cursor of a column is in the column's listing.
//
// Parameters:
//   - pane: the column.
//
// Returns:
//   - int: the cursor's row.
func (s *State) Cursor(pane Pane) int {
	return s.position(pane).Cursor
}

// Focus returns the column the keys move in.
//
// Returns:
//   - Pane: the column in focus.
func (s *State) Focus() Pane {
	return s.focus
}

// Focused returns the row under the cursor of the column in focus as the row the shared keys act
// on: an artist, an album or a track.
//
// Returns:
//   - panel.Row: the row.
//   - bool: whether the cursor is on a loaded row.
func (s *State) Focused() (panel.Row, bool) {
	switch s.focus {
	case PaneArtists:
		row := panel.RowOf(favorites.KindArtist)
		artist, ok := s.artists.Focused()

		row.Artist = artist

		return row, ok
	case PaneAlbums:
		row := panel.RowOf(favorites.KindAlbum)
		album, ok := s.albums.Focused()

		row.Album = album

		return row, ok
	case PaneTracks:
		if s.trackList.Cursor >= len(s.tracks) {
			return panel.Row{}, false
		}

		row := panel.RowOf(favorites.KindTrack)

		row.Track = s.tracks[s.trackList.Cursor]

		return row, true
	default:
		return panel.Row{}, false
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
	for artist := range s.Artists() {
		keys = append(keys, favorites.ArtistKey(&artist))
	}

	return panel.TrackKeys(panel.AlbumKeys(keys, s.Albums()), s.Tracks())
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

// Source returns the display name of the listed source, such as "Local".
//
// Returns:
//   - string: the name, or "" before the view first opens.
func (s *State) Source() string {
	return s.source
}

// Tracks returns the tracks of the picked album.
//
// Returns:
//   - [iter.Seq][catalog.Track]: the tracks, in disc and track order.
func (s *State) Tracks() iter.Seq[catalog.Track] {
	return slices.Values(s.tracks)
}
