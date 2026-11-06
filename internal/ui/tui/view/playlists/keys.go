// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package playlists

import (
	"context"

	tea "charm.land/bubbletea/v2"

	"github.com/nicholas-fedor/gofi/internal/library/favorites"
	"github.com/nicholas-fedor/gofi/internal/media"
	"github.com/nicholas-fedor/gofi/internal/playback"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/keymap"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/paging"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/view"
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

// gridKey hands a key press to the grid: the view toggle key, and while the grid shows, the keys
// that move between its cards. The playlist detail, while it shows, takes the keys instead.
//
// Parameters:
//   - key: the key press.
//
// Returns:
//   - tea.Cmd: the command that loads the playlists the grid shows, or nil.
//   - bool: whether the grid took the key.
func (s *State) gridKey(key string) (tea.Cmd, bool) {
	if s.detail != nil {
		return nil, false
	}

	if !s.grid.Key(key, s.playlists) {
		return nil, false
	}

	return s.Load(), true
}

// Key acts on a key press. While the source menu shows, it takes every key but the quit keys.
// Otherwise:
//   - [ and ] list the source before or after the one listed, and ctrl+s opens the source menu
//     while the listing shows.
//   - the keys that edit gofi's own playlists and the detail's own keys, and the grid's keys.
//   - enter opens the playlist under the cursor, or asks to create one on the create row.
//   - a and A add the playlist under the cursor to the queue.
//   - the list keys move the cursor.
//
// In the detail, enter plays from the track under the cursor, a and A add, and esc closes it.
//
// Parameters:
//   - key: the key press.
//
// Returns:
//   - tea.Cmd: the command the key starts, or nil.
//   - bool: whether the view took the key. The view leaves the keys it binds none of to the TUI.
func (s *State) Key(key, _ string) (tea.Cmd, bool) {
	if s.pickers.Menu() {
		return s.pickers.Key(key)
	}

	if key != keymap.SourceMenu || s.detail == nil {
		if cmd, ok := s.pickers.Key(key); ok {
			return cmd, true
		}
	}

	if cmd, ok := s.viewKey(key); ok {
		return cmd, true
	}

	if s.detail != nil {
		return s.openKey(key)
	}

	return s.listingKey(key)
}

// listingKey acts on the keys of the listing: enter opens the playlist under the cursor, or asks
// to create one on the create row, a and A add the playlist to the queue, and the list keys move
// the cursor.
//
// Parameters:
//   - key: the key press.
//
// Returns:
//   - tea.Cmd: the command the key starts, or nil.
//   - bool: whether the listing took the key.
func (s *State) listingKey(key string) (tea.Cmd, bool) {
	switch key {
	case keymap.Enter:
		if s.creating() {
			return ask(CreateAskMsg{Request: nil}), true
		}

		return s.openDetail(), true
	case keymap.Add, keymap.AddAlbum, keymap.AddAlbumShift:
		ctrl := s.rt.Player

		return s.withPlaylist(func(ctx context.Context, items []playback.Item) error {
			return addAll(ctx, ctrl, items)
		}), true
	default:
		if !paging.Moves(key) {
			return nil, false
		}

		s.playlists.Move(key)

		return s.Load(), true
	}
}

// openKey acts on the keys of the playlist detail: esc closes it, and the detail takes its own.
//
// Parameters:
//   - key: the key press.
//
// Returns:
//   - tea.Cmd: the command the key starts, or nil.
//   - bool: whether the detail took the key.
func (s *State) openKey(key string) (tea.Cmd, bool) {
	if key == keymap.Esc {
		s.Close()

		return nil, true
	}

	return s.detail.key(key)
}

// viewKey hands a key press to the view before the global keys. First come the keys that edit
// gofi's own lists, on the list or in a detail. Then come the keys of Favorites and Recently
// played, and then the grid's.
//
// Parameters:
//   - key: the key press.
//
// Returns:
//   - tea.Cmd: the command the key starts, or nil.
//   - bool: whether the view took the key.
func (s *State) viewKey(key string) (tea.Cmd, bool) {
	if cmd, ok := s.listKey(key); ok {
		return cmd, true
	}

	if cmd, ok := s.detailKey(key); ok {
		return cmd, true
	}

	return s.gridKey(key)
}

// builtinKey handles the keys of Favorites and Recently played that a detail's own keys leave.
// Enter on a station asks to play it. On Favorites, enter on an album or an artist asks to open
// it on its source, and x asks to unmark the favorite under the cursor at once. Enter on a track
// plays the list's tracks from it, as the detail's own keys do.
//
// Parameters:
//   - key: the key press.
//
// Returns:
//   - tea.Cmd: the ask, or nil.
//   - bool: whether the key was one of them.
func (s *State) builtinKey(key string) (tea.Cmd, bool) {
	row, ok := s.detailRow()

	switch {
	case !ok:
		return nil, key == keymap.Remove
	case key == keymap.Remove && row.Favorite != nil:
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
		return ask(view.OpenArtistMsg{Artist: media.Artist{
			Source: row.Favorite.Source, Ref: row.Favorite.Ref, Name: row.Favorite.Title, Albums: 0,
		}}), true
	default:
		return nil, false
	}
}

// detailKey handles the keys of a detail of gofi's own lists. On one of the user's playlists, it
// takes the keys that edit the playlist. On Favorites and Recently played, enter on a station asks
// to play it. On Favorites, enter on an album or an artist asks to open it, and x unmarks the
// favorite under the cursor.
//
// Parameters:
//   - key: the key press.
//
// Returns:
//   - tea.Cmd: the command the key starts, or nil.
//   - bool: whether the key was one of them.
func (s *State) detailKey(key string) (tea.Cmd, bool) {
	open := s.detail

	switch {
	case open == nil:
		return nil, false
	case open.builtin() != "":
		return s.builtinKey(key)
	case !open.own() || s.deps.Library == nil:
		return nil, false
	default:
		return s.editKey(key)
	}
}
