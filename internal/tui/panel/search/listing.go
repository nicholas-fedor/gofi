// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package search

import (
	"iter"

	"github.com/nicholas-fedor/gofi/internal/catalog"
	"github.com/nicholas-fedor/gofi/internal/library/favorites"
	"github.com/nicholas-fedor/gofi/internal/tui/components/artwork"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/layout"
	"github.com/nicholas-fedor/gofi/internal/tui/panel/view"
)

// Albums returns the albums the results hold, group by group.
//
// Returns:
//   - [iter.Seq][catalog.Album]: the albums.
func (s *State) Albums() iter.Seq[catalog.Album] {
	return func(yield func(catalog.Album) bool) {
		for i := range s.groups {
			for _, album := range s.groups[i].results.Albums {
				if !yield(album) {
					return
				}
			}
		}
	}
}

// Box returns what the header's search box shows. A nil view shows the closed box.
//
// Returns:
//   - view.SearchBox: the search input while the view shows, with ScopeZone as its scope's tag,
//     or else the closed box.
func (s *State) Box() view.SearchBox {
	if !s.Showing() {
		return view.SearchBox{Query: "", Scope: "", Kind: "", ScopeTag: nil, Open: false, Typing: false}
	}

	return view.SearchBox{
		Query: s.query, Scope: s.scopeName(), Kind: s.kindName(), ScopeTag: ScopeZone{}, Open: true, Typing: s.typing,
	}
}

// FocusedAlbum returns the album under the cursor, whose source Key and Ref load its tracks.
//
// Returns:
//   - catalog.Album: the album.
//   - bool: whether the cursor is on an album.
func (s *State) FocusedAlbum() (catalog.Album, bool) {
	line, ok := s.selected()
	if !ok || line.kind != kindAlbum {
		return catalog.Album{}, false
	}

	return s.groups[line.group].results.Albums[line.index], true
}

// FocusedArtist returns the artist under the cursor, whose source Key and Ref list their
// albums.
//
// Returns:
//   - catalog.Artist: the artist.
//   - bool: whether the cursor is on an artist.
func (s *State) FocusedArtist() (catalog.Artist, bool) {
	line, ok := s.selected()
	if !ok || line.kind != kindArtist {
		return catalog.Artist{}, false
	}

	return s.groups[line.group].results.Artists[line.index], true
}

// FocusedTrack returns the track under the cursor, to play or add.
//
// Returns:
//   - catalog.Track: the track.
//   - bool: whether the cursor is on a track.
func (s *State) FocusedTrack() (catalog.Track, bool) {
	line, ok := s.selected()
	if !ok || line.kind != kindTrack {
		return catalog.Track{}, false
	}

	return s.groups[line.group].results.Tracks[line.index], true
}

// Holds reports whether the search holds a query and its results, so they can show again.
//
// Returns:
//   - bool: whether the search has a query.
func (s *State) Holds() bool {
	return len(s.groups) > 0
}

// Focused returns the row the shared keys act on: the artist, the album or the track under the
// cursor. A playlist found by a search is no such row.
//
// Returns:
//   - view.Row: the row.
//   - bool: whether the cursor is on such a row.
func (s *State) Focused() (view.Row, bool) {
	if artist, ok := s.FocusedArtist(); ok {
		row := view.RowOf(favorites.KindArtist)

		row.Artist = artist

		return row, true
	}

	if album, ok := s.FocusedAlbum(); ok {
		row := view.RowOf(favorites.KindAlbum)

		row.Album = album

		return row, true
	}

	if track, ok := s.FocusedTrack(); ok {
		row := view.RowOf(favorites.KindTrack)

		row.Track = track

		return row, true
	}

	return view.Row{}, false
}

// Art returns no art tiles, since the Search view shows no cover.
//
// Parameters:
//   - _: unused.
//
// Returns:
//   - []artwork.Want: always nil.
func (s *State) Art(layout.Rect) []artwork.Want {
	return nil
}

// Crumbs returns the view's title, its place in the breadcrumb.
//
// Returns:
//   - []string: the title.
func (s *State) Crumbs() []string {
	return []string{Title}
}

// Marked appends the keys of the albums and the tracks the results hold.
//
// Parameters:
//   - keys: the keys so far.
//
// Returns:
//   - []favorites.Key: keys with the results'.
func (s *State) Marked(keys []favorites.Key) []favorites.Key {
	return view.TrackKeys(view.AlbumKeys(keys, s.Albums()), s.Tracks())
}

// Menu reports whether the view shows an open menu, which the Search view never does.
//
// Returns:
//   - bool: always false.
func (s *State) Menu() bool {
	return false
}

// Showing reports whether the view shows in place of the open view. A nil view does not.
//
// Returns:
//   - bool: whether the view shows.
func (s *State) Showing() bool {
	return s != nil && s.shown
}

// Tracks returns the tracks the results hold, group by group.
//
// Returns:
//   - [iter.Seq][catalog.Track]: the tracks.
func (s *State) Tracks() iter.Seq[catalog.Track] {
	return func(yield func(catalog.Track) bool) {
		for i := range s.groups {
			for _, track := range s.groups[i].results.Tracks {
				if !yield(track) {
					return
				}
			}
		}
	}
}

// Typing reports whether the view shows with its input in focus, so it takes every key that
// types. A nil view does not.
//
// Returns:
//   - bool: whether the input has focus.
func (s *State) Typing() bool {
	return s.Showing() && s.typing
}

// focusedPlaylist returns the playlist under the cursor, whose source Key and Ref load its
// videos.
//
// Returns:
//   - catalog.Playlist: the playlist.
//   - bool: whether the cursor is on a playlist.
func (s *State) focusedPlaylist() (catalog.Playlist, bool) {
	line, ok := s.selected()
	if !ok || line.kind != kindPlaylist {
		return catalog.Playlist{}, false
	}

	return s.groups[line.group].results.Playlists[line.index], true
}
