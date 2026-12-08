// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package playlists

import (
	"context"

	tea "charm.land/bubbletea/v2"

	"github.com/nicholas-fedor/gofi/internal/catalog"
	"github.com/nicholas-fedor/gofi/internal/library"
	"github.com/nicholas-fedor/gofi/internal/playback/queue"
	"github.com/nicholas-fedor/gofi/internal/source"
	"github.com/nicholas-fedor/gofi/internal/tui/components/paging"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/keymap"
	"github.com/nicholas-fedor/gofi/internal/tui/panel/playlists/detail"
	"github.com/nicholas-fedor/gofi/internal/tui/panel/view"
)

// act hands the items that play a playlist to the controller, such as playing them or adding
// them to the queue.
type act func(ctx context.Context, items []queue.Item) error

// Key acts on a key press.
//
// While a menu of the pickers shows, it takes every key but the quit keys. Otherwise:
//   - [ and ] list the source before or after the one listed. While the listing shows, ctrl+s
//     opens the source menu and ctrl+o the sort menu.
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
		return s.refresh(), true
	}

	if s.detail == nil || (key != keymap.SourceMenu && key != keymap.SortMenu) {
		if cmd, ok := s.pickers.Key(key); ok {
			return cmd, true
		}
	}

	if s.detail != nil {
		return s.openKey(key)
	}

	if cmd, ok := s.viewKey(key); ok {
		return cmd, true
	}

	return s.listingKey(key)
}

// loadFrom loads the tracks of a playlist from its source and hands them to act.
//
// It runs outside the update loop, under the lineup's generation. The outcome comes back as the
// caller's own through the Load dependency. When the tracks do not load, the failure shows as
// "Could not load playlist".
//
// Parameters:
//   - src: the playlist's source.
//   - playlist: the playlist.
//   - act: what to do with the playlist's tracks.
//
// Returns:
//   - tea.Cmd: the command, or nil when the source lists no playlists.
func (s *State) loadFrom(src *listedSource, playlist *catalog.Playlist, act act) tea.Cmd {
	lister := src.Lists
	if lister == nil {
		return nil
	}

	_, gen := s.rt.Lineup.Generation()
	own, warm, origin := s.own(src), src.Warm, playlist.Origin()

	return s.deps.Load(src.Key, gen, func(ctx context.Context) ([]queue.Item, error) {
		return library.PlaylistItems(ctx, lister, warm, own, origin)
	}, act)
}

// builtins returns gofi's built-in lists when the source is gofi's own playlists, which list
// them.
//
// Parameters:
//   - src: the source.
//
// Returns:
//   - detail.Builtins: the built-in lists, or nil for another source or while gofi keeps none.
//
//nolint:ireturn // Another source must reach the caller as a nil interface.
func (s *State) builtins(src *listedSource) detail.Builtins {
	if src.Key != source.PlaylistsKey {
		return nil
	}

	return s.deps.Builtins
}

// gridKey hands a key press to the grid: the view toggle key, and while the grid shows, the keys
// that move between its cards.
//
// The playlist detail, while it shows, takes the keys instead.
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

	return s.load(), true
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
			return s.newAsk(), true
		}

		return s.openDetail(), true
	case keymap.Add, keymap.AddAlbum, keymap.AddAlbumShift:
		ctrl := s.rt.Player

		return s.withPlaylist(func(ctx context.Context, items []queue.Item) error {
			return view.AddToQueue(ctx, ctrl, items)
		}), true
	default:
		if !paging.Moves(key) {
			return nil, false
		}

		s.playlists.Move(key)

		return s.load(), true
	}
}

// openKey acts on the keys of the playlist detail: the detail takes its own, esc among them while
// rows are picked, and any other esc closes it.
//
// Parameters:
//   - key: the key press.
//
// Returns:
//   - tea.Cmd: the command the key starts, or nil.
//   - bool: whether the detail took the key.
func (s *State) openKey(key string) (tea.Cmd, bool) {
	if cmd, ok := s.detail.Key(key); ok {
		return cmd, true
	}

	if key == keymap.Esc {
		s.close()

		return nil, true
	}

	return nil, false
}

// own returns gofi's own playlists when a source is them.
//
// Parameters:
//   - src: the source.
//
// Returns:
//   - detail.Library: the playlists, or nil for another source or while gofi keeps none.
//
//nolint:ireturn // gofi's own playlists are read through the contract the view consumes.
func (s *State) own(src *listedSource) detail.Library {
	if src.Key != source.PlaylistsKey {
		return nil
	}

	return s.deps.Library
}

// viewKey hands a key press of the listing to the view before the global keys: first the keys
// that edit gofi's own lists, then the grid's.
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

	return s.gridKey(key)
}

// withPlaylist loads the tracks of the playlist under the cursor and hands them to act, outside
// the update loop.
//
// Parameters:
//   - act: what to do with the playlist's tracks.
//
// Returns:
//   - tea.Cmd: the command, or nil when the view lists no source or the cursor is on no loaded
//     playlist.
func (s *State) withPlaylist(act act) tea.Cmd {
	src, ok := s.sourceOf(s.key)
	if !ok {
		return nil
	}

	playlist, ok := s.playlists.Focused()
	if !ok {
		return nil
	}

	return s.loadFrom(&src, &playlist, act)
}
