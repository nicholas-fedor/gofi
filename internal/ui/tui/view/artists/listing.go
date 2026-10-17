// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package artists

import (
	"iter"
	"slices"

	"github.com/nicholas-fedor/gofi/internal/sources"
)

// Row is the row under the cursor of the column in focus: an artist, an album or a track, as
// Pane says.
type Row struct {
	// Artist is the artist, in the Artists column.
	Artist sources.Artist
	// Album is the album, in the Albums column.
	Album sources.Album
	// Track is the track, in the Tracks column.
	Track sources.Track
	// Pane is the column the row is in.
	Pane Pane
}

// Albums returns the albums of the picked artist that have loaded.
//
// Returns:
//   - [iter.Seq][sources.Album]: the albums, in the Albums column's order.
func (s *State) Albums() iter.Seq[sources.Album] {
	return s.albums.All()
}

// Artists returns the artists of the listed source that have loaded.
//
// Returns:
//   - [iter.Seq][sources.Artist]: the artists, sorted by name.
func (s *State) Artists() iter.Seq[sources.Artist] {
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

// Focused returns the row under the cursor of the column in focus: an artist, an album or a
// track.
//
// Returns:
//   - Row: the row.
//   - bool: whether the cursor is on a loaded row.
func (s *State) Focused() (Row, bool) {
	row := Row{Artist: sources.Artist{}, Album: sources.Album{}, Track: sources.Track{}, Pane: s.focus}

	switch s.focus {
	case PaneArtists:
		artist, ok := s.artists.Row(s.artistList.Cursor)

		row.Artist = artist

		return row, ok
	case PaneAlbums:
		album, ok := s.albums.Row(s.albumList.Cursor)

		row.Album = album

		return row, ok
	case PaneTracks:
		if s.trackList.Cursor >= len(s.tracks) {
			return Row{}, false
		}

		row.Track = s.tracks[s.trackList.Cursor]

		return row, true
	default:
		return Row{}, false
	}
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
//   - [iter.Seq][sources.Track]: the tracks, in disc and track order.
func (s *State) Tracks() iter.Seq[sources.Track] {
	return slices.Values(s.tracks)
}
