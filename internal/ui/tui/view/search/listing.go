// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package search

import (
	"iter"

	"github.com/nicholas-fedor/gofi/internal/sources"
)

// Albums returns the albums the results hold, group by group.
//
// Returns:
//   - [iter.Seq][sources.Album]: the albums.
func (s *State) Albums() iter.Seq[sources.Album] {
	return func(yield func(sources.Album) bool) {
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
//   - Box: the search input while the view shows, or else the closed box.
func (s *State) Box() Box {
	if !s.Showing() {
		return Box{query: "", scope: "", kind: "", open: false, typing: false}
	}

	return Box{query: s.query, scope: s.scopeName(), kind: s.kindName(), open: true, typing: s.typing}
}

// FocusedAlbum returns the album under the cursor, whose source Key and Ref load its tracks.
//
// Returns:
//   - sources.Album: the album.
//   - bool: whether the cursor is on an album.
func (s *State) FocusedAlbum() (sources.Album, bool) {
	line, ok := s.selected()
	if !ok || line.kind != kindAlbum {
		return sources.Album{}, false
	}

	return s.groups[line.group].results.Albums[line.index], true
}

// FocusedArtist returns the artist under the cursor, whose source Key and Ref list their
// albums.
//
// Returns:
//   - sources.Artist: the artist.
//   - bool: whether the cursor is on an artist.
func (s *State) FocusedArtist() (sources.Artist, bool) {
	line, ok := s.selected()
	if !ok || line.kind != kindArtist {
		return sources.Artist{}, false
	}

	return s.groups[line.group].results.Artists[line.index], true
}

// FocusedTrack returns the track under the cursor, to play or add.
//
// Returns:
//   - sources.Track: the track.
//   - bool: whether the cursor is on a track.
func (s *State) FocusedTrack() (sources.Track, bool) {
	line, ok := s.selected()
	if !ok || line.kind != kindTrack {
		return sources.Track{}, false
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
//   - [iter.Seq][sources.Track]: the tracks.
func (s *State) Tracks() iter.Seq[sources.Track] {
	return func(yield func(sources.Track) bool) {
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
//   - sources.Playlist: the playlist.
//   - bool: whether the cursor is on a playlist.
func (s *State) focusedPlaylist() (sources.Playlist, bool) {
	line, ok := s.selected()
	if !ok || line.kind != kindPlaylist {
		return sources.Playlist{}, false
	}

	return s.groups[line.group].results.Playlists[line.index], true
}
