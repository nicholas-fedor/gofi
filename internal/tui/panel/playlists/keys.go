// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package playlists

import (
	"context"
	"fmt"

	tea "charm.land/bubbletea/v2"

	"github.com/nicholas-fedor/gofi/internal/catalog"
	"github.com/nicholas-fedor/gofi/internal/library/favorites"
	"github.com/nicholas-fedor/gofi/internal/library/stations"
	"github.com/nicholas-fedor/gofi/internal/playback/queue"
	"github.com/nicholas-fedor/gofi/internal/tui/components/paging"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/ask"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/keymap"
	"github.com/nicholas-fedor/gofi/internal/tui/panel/view"
)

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
//   - ctrl+r refreshes the view's own source, in place of the active one.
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

	if key == keymap.Refresh {
		return s.Refresh(), true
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
			return ask.Ask(ask.NewPlaylistMsg{Then: nil}), true
		}

		return s.openDetail(), true
	case keymap.Add, keymap.AddAlbum, keymap.AddAlbumShift:
		ctrl := s.rt.Player

		return s.withPlaylist(func(ctx context.Context, items []queue.Item) error {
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
// Enter on a station plays it. On Favorites, enter on an album or an artist asks to open it on its
// source, and x asks to unmark the favorite under the cursor at once. Enter on a track plays the
// list's tracks from it, as the detail's own keys do.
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
		return ask.Ask(view.UnfavorMsg{Favorite: *row.Favorite}), true
	case key != keymap.Enter:
		return nil, false
	default:
		return s.openRow(&row)
	}
}

// openRow acts on enter on a row of Favorites or Recently played: a station plays, and an album or
// an artist asks to open on its source. A track is left to the detail's own keys.
//
// Parameters:
//   - row: the row.
//
// Returns:
//   - tea.Cmd: the play or the ask, or nil.
//   - bool: whether the row is one enter acts on.
func (s *State) openRow(row *Row) (tea.Cmd, bool) {
	switch {
	case row.Kind == favorites.KindStation && row.Favorite != nil:
		return s.playStation(row.Favorite.Ref), true
	case row.Kind == favorites.KindStation && row.Play != nil:
		return s.playStation(row.Play.Ref), true
	case row.Kind == favorites.KindAlbum:
		return ask.Ask(view.OpenAlbumMsg{Album: row.Favorite.AsAlbum()}), true
	case row.Kind == favorites.KindArtist:
		return ask.Ask(view.OpenArtistMsg{Artist: catalog.Artist{
			Source: row.Favorite.Source, Ref: row.Favorite.Ref, Name: row.Favorite.Title, Albums: 0,
		}}), true
	default:
		return nil, false
	}
}

// playStation plays the station a row of Favorites or Recently played names, found by its ID
// among the stations the user added. A failure reaches the TUI as the runtime's calls report it.
//
// Parameters:
//   - ref: the station's ID.
//
// Returns:
//   - tea.Cmd: the play, or nil while gofi keeps no stations here.
func (s *State) playStation(ref string) tea.Cmd {
	kept, player := s.deps.Stations, s.rt.Player
	if kept == nil {
		return nil
	}

	return s.rt.Call(func(ctx context.Context) error {
		station, err := kept.Find(ctx, ref)
		if err != nil {
			return fmt.Errorf("find station: %w", err)
		}

		item := stations.Item(station.Name, station.URL, station.Codec, station.Kbps)

		err = player.Play(ctx, []queue.Item{item}, 0)
		if err != nil {
			return fmt.Errorf("play station: %w", err)
		}

		return nil
	})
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
