// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package playlists

import (
	"context"

	tea "charm.land/bubbletea/v2"

	"github.com/nicholas-fedor/gofi/internal/library/favorites"
	"github.com/nicholas-fedor/gofi/internal/playback"
	"github.com/nicholas-fedor/gofi/internal/sources"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/keymap"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/paging"
)

// UnfavorAskMsg asks the caller to unmark a favorite of Favorites, as the favorite key does.
type UnfavorAskMsg struct {
	// Favorite is the favorite.
	Favorite favorites.Favorite
}

// StationAskMsg asks the caller to play a station of Favorites or Recently played, found by its
// ID among the stations the user added.
type StationAskMsg struct {
	// Ref is the station's ID.
	Ref string
}

// AlbumAskMsg asks the caller to open the album detail of a favorite album on its source, which
// becomes the active one.
type AlbumAskMsg struct {
	// Favorite is the album's favorite.
	Favorite favorites.Favorite
}

// ArtistAskMsg asks the caller to open the albums of a favorite artist on its source.
type ArtistAskMsg struct {
	// Artist is the artist.
	Artist sources.Artist
}

// GridKey hands a key press to the grid: the view toggle key, and while the grid shows, the keys
// that move between its cards. The playlist detail, while it shows, takes the keys instead.
//
// Parameters:
//   - key: the key press.
//
// Returns:
//   - tea.Cmd: the command that loads the playlists the grid shows, or nil.
//   - bool: whether the grid took the key.
func (s *State) GridKey(key string) (tea.Cmd, bool) {
	if s.detail != nil {
		return nil, false
	}

	pages, ok := s.grid.Key(key, s.playlists, &s.list)
	if ok {
		s.follow()
	}

	return s.fetch(pages), ok
}

// Key handles a key press of the view's list or of its detail that the global keys leave. On the
// list, enter opens the detail of the playlist under the cursor, or asks for the New playlist
// dialog on the row that creates one, a and A add its tracks to the queue, and the list keys move
// the cursor. The detail takes its own keys.
//
// Parameters:
//   - key: the key press.
//
// Returns:
//   - tea.Cmd: the command the key starts, or nil.
//   - bool: whether the key was the view's.
func (s *State) Key(key string) (tea.Cmd, bool) {
	if s.detail != nil {
		return s.detail.key(key)
	}

	switch key {
	case keymap.Enter:
		if s.creating() {
			return ask(CreateAskMsg{Request: nil}), true
		}

		return s.openDetail(), true
	case keymap.Add, keymap.AddAlbum, keymap.AddAlbumShift:
		ctrl := s.deps.Ctrl

		return s.withPlaylist(func(ctx context.Context, items []playback.Item) error {
			return addAll(ctx, ctrl, items)
		}), true
	default:
		s.list.Cursor = paging.Moved(s.list.Cursor, s.count(), s.rows, key)
		s.follow()

		return s.Load(), true
	}
}

// ViewKey hands a key press to the view before the global keys: the keys that edit gofi's own
// lists, on the list or in a detail, the keys of Favorites and Recently played, and then the
// grid's.
//
// Parameters:
//   - key: the key press.
//
// Returns:
//   - tea.Cmd: the command the key starts, or nil.
//   - bool: whether the view took the key.
func (s *State) ViewKey(key string) (tea.Cmd, bool) {
	if cmd, ok := s.listKey(key); ok {
		return cmd, true
	}

	if cmd, ok := s.detailKey(key); ok {
		return cmd, true
	}

	return s.GridKey(key)
}

// builtinKey handles the keys of Favorites and Recently played that a detail's own keys leave:
// enter on a station asks to play it, and on Favorites, enter on an album or an artist asks to
// open it on its source, and x asks to unmark the favorite under the cursor at once. Enter on a
// track plays the list's tracks from it, as the detail's own keys do.
//
// Parameters:
//   - key: the key press.
//
// Returns:
//   - tea.Cmd: the ask, or nil.
//   - bool: whether the key was one of them.
func (s *State) builtinKey(key string) (tea.Cmd, bool) {
	row, ok := s.Focused()

	switch {
	case !ok:
		return nil, key == removeKey
	case key == removeKey && row.Favorite != nil:
		return ask(UnfavorAskMsg{Favorite: *row.Favorite}), true
	case key != keymap.Enter:
		return nil, false
	default:
		return openRow(&row)
	}
}

// openRow asks for what enter on a row of Favorites or Recently played opens: a station plays,
// and an album or an artist opens on its source. A track is left to the detail's own keys.
//
// Parameters:
//   - row: the row.
//
// Returns:
//   - tea.Cmd: the ask, or nil.
//   - bool: whether the row is one enter asks for.
func openRow(row *Row) (tea.Cmd, bool) {
	switch {
	case row.Kind == favorites.KindStation && row.Favorite != nil:
		return ask(StationAskMsg{Ref: row.Favorite.Ref}), true
	case row.Kind == favorites.KindStation && row.Play != nil:
		return ask(StationAskMsg{Ref: row.Play.Ref}), true
	case row.Kind == favorites.KindAlbum:
		return ask(AlbumAskMsg{Favorite: *row.Favorite}), true
	case row.Kind == favorites.KindArtist:
		return ask(ArtistAskMsg{Artist: sources.Artist{
			Source: row.Favorite.Source, Ref: row.Favorite.Ref, Name: row.Favorite.Title, Albums: 0,
		}}), true
	default:
		return nil, false
	}
}

// detailKey handles the keys of a detail of gofi's own lists: on one of the user's playlists,
// the keys that edit it, and on Favorites and Recently played, the keys builtinKey takes.
//
// Parameters:
//   - key: the key press.
//
// Returns:
//   - tea.Cmd: the command the key starts, or nil.
//   - bool: whether the key was one of them.
func (s *State) detailKey(key string) (tea.Cmd, bool) {
	detail := s.detail

	switch {
	case detail == nil:
		return nil, false
	case detail.builtin() != "":
		return s.builtinKey(key)
	case !detail.own() || s.deps.Library == nil:
		return nil, false
	default:
		return s.editKey(key)
	}
}
