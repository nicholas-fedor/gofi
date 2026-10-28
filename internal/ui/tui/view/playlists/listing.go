// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package playlists

import (
	"iter"
	"slices"

	"github.com/nicholas-fedor/gofi/internal/library"
	"github.com/nicholas-fedor/gofi/internal/library/favorites"
	"github.com/nicholas-fedor/gofi/internal/library/history"
	"github.com/nicholas-fedor/gofi/internal/media"
	"github.com/nicholas-fedor/gofi/internal/source"
)

// Row is the row under the cursor of the playlist detail, which the favorite and add to playlist
// keys act on: a favorite of Favorites, a play of Recently played, or a track.
type Row struct {
	// Favorite is the row of Favorites, or nil.
	Favorite *favorites.Favorite
	// Play is the row of Recently played, or nil.
	Play *history.Play
	// Track is the row's track.
	Track media.Track
	// Kind is what the row is.
	Kind favorites.Kind
}

// Close closes the playlist detail, so the listing shows again.
func (s *State) Close() {
	s.detail = nil
}

// Cursor returns where the cursor is in the listing.
//
// Returns:
//   - int: the cursor's row.
func (s *State) Cursor() int {
	return s.playlists.Cursor()
}

// Detailed reports whether the playlist detail shows in place of the listing.
//
// Returns:
//   - bool: whether it does.
func (s *State) Detailed() bool {
	return s.detail != nil
}

// Focused returns the row under the cursor of the playlist detail. The listing has no row the
// keys act on.
//
// Returns:
//   - Row: the row.
//   - bool: whether the cursor is on a loaded row of the detail.
func (s *State) Focused() (Row, bool) {
	none := Row{Favorite: nil, Play: nil, Track: media.Track{}, Kind: favorites.AnyKind}

	if s.detail == nil {
		return none, false
	}

	detail := s.detail
	at := detail.list.Pos.Cursor

	if at >= len(detail.list.Tracks) {
		return none, false
	}

	row := Row{Favorite: nil, Play: nil, Track: detail.list.Tracks[at], Kind: favorites.KindTrack}

	switch detail.builtin() {
	case library.FavoritesRef:
		if at < len(detail.favorites) {
			row.Favorite, row.Kind = &detail.favorites[at], detail.favorites[at].Kind
		}
	case library.RecentRef:
		if at < len(detail.plays.Plays) {
			row.Play = &detail.plays.Plays[at]
			if row.Play.Source == source.RadioKey {
				row.Kind = favorites.KindStation
			}
		}
	default:
		// The row is a track of the playlist.
	}

	return row, true
}

// GridOn reports whether the cover grid shows in place of the list.
//
// Returns:
//   - bool: whether it does.
func (s *State) GridOn() bool {
	return s.grid.On()
}

// Loaded reports whether the playlist detail's tracks have arrived.
//
// Returns:
//   - bool: whether they have, false while no detail shows.
func (s *State) Loaded() bool {
	return s.detail != nil && s.detail.list.Loaded
}

// Opened returns the playlist the detail shows, as the listing gives its row.
//
// Returns:
//   - media.Album: the playlist's row.
//   - bool: whether a detail shows.
func (s *State) Opened() (media.Album, bool) {
	if s.detail == nil {
		return media.Album{}, false
	}

	return s.detail.album, true
}

// Shown returns the playlists of the cards the grid shows in a panel, as the grid lays them out.
// A card whose playlist is still loading is left out.
//
// Parameters:
//   - width: the width of the panel, including its border.
//   - height: the height of the panel, including its border.
//
// Returns:
//   - []media.Album: the loaded playlists in view.
func (s *State) Shown(width, height int) []media.Album {
	first, cards := s.grid.Span(width, height, s.playlists.Cursor(), s.playlists.Bound())
	shown := make([]media.Album, 0, cards)

	for i := first; i < first+cards; i++ {
		if playlist, ok := s.playlists.Row(i); ok {
			shown = append(shown, playlist)
		}
	}

	return shown
}

// SourceKey returns the key of the source the view lists.
//
// Returns:
//   - string: the key, or "" until the view first opens.
func (s *State) SourceKey() string {
	return s.key
}

// SourceName returns the display name of the source the view lists.
//
// Returns:
//   - string: the name, such as "Navidrome", or "" until the view first opens.
func (s *State) SourceName() string {
	return s.source
}

// Tracks returns the tracks of the playlist detail that have loaded.
//
// Returns:
//   - [iter.Seq][media.Track]: the tracks, in playlist order, or none while no detail shows.
func (s *State) Tracks() iter.Seq[media.Track] {
	if s.detail == nil {
		return slices.Values([]media.Track(nil))
	}

	return slices.Values(s.detail.list.Tracks)
}
