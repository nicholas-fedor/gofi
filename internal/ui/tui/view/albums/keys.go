// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package albums

import (
	"context"
	"fmt"

	tea "charm.land/bubbletea/v2"

	"github.com/nicholas-fedor/gofi/internal/playback"
	"github.com/nicholas-fedor/gofi/internal/source"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/keymap"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/paging"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/view"
)

// Key acts on a key press. While a menu of the panel's pickers shows, the menu takes every key
// but the quit keys. While the album detail shows, it takes its keys. Otherwise:
//   - [ and ] ask the TUI to make the source before or after the active one active.
//   - ctrl+s opens the source menu, and ctrl+o the sort menu.
//   - the grid's keys move between its cards and v shows the list or the grid.
//   - enter opens the album under the cursor in the album detail.
//   - a and A add the album under the cursor to the queue.
//   - esc leaves an artist's albums, which the TUI handles.
//   - the list keys move the cursor.
//
// Parameters:
//   - key: the key press.
//
// Returns:
//   - tea.Cmd: the command the key starts, or nil.
//   - bool: whether the view took the key. The view leaves the keys it binds none of to the TUI.
func (s *State) Key(key, _ string) (tea.Cmd, bool) {
	switch {
	case s.pickers.Menu():
		return s.pickers.Key(key)
	case s.detail.Showing():
		if key == keymap.PrevSource || key == keymap.NextSource {
			return s.pickers.Key(key)
		}

		return s.detail.Key(key)
	default:
		// The pickers, the grid and the list act on the key below.
	}

	if cmd, ok := s.pickers.Key(key); ok {
		return cmd, true
	}

	if s.grid.Key(key, s.albums) {
		return s.Load(), true
	}

	return s.listKey(key)
}

// listKey acts on the list's keys: enter opens the album under the cursor, a and A add it, esc
// asks the TUI to leave the artist whose albums the view lists, and the list keys move the cursor.
//
// Parameters:
//   - key: the key press.
//
// Returns:
//   - tea.Cmd: the command the key starts, or nil.
//   - bool: whether the key is one the list takes.
func (s *State) listKey(key string) (tea.Cmd, bool) {
	switch key {
	case keymap.Enter:
		return s.openFocused(), true
	case keymap.Add, keymap.AddAlbum, keymap.AddAlbumShift:
		return s.add(), true
	case keymap.Esc:
		if s.artist.Ref == "" {
			return nil, false
		}

		return func() tea.Msg { return view.CloseArtistMsg{} }, true
	default:
		if !paging.Moves(key) {
			return nil, false
		}

		s.held = ""
		s.albums.Move(key)

		return s.Load(), true
	}
}

// add loads the tracks of the album under the cursor and appends them to the queue, outside the
// update loop. The load reports how it went for the active source in the current generation.
//
// Returns:
//   - tea.Cmd: the command, or nil when there is no source or the cursor is on no loaded album.
func (s *State) add() tea.Cmd {
	src, ok := s.rt.Lineup.Active()
	if !ok {
		return nil
	}

	album, ok := s.albums.Focused()
	if !ok {
		return nil
	}

	_, gen := s.rt.Lineup.Generation()
	browser, ref, ctrl := src.Browser, album.Ref, s.rt.Player

	return s.rt.Load(src.Key, gen, func(ctx context.Context) ([]playback.Item, error) {
		return source.AlbumItems(ctx, browser, ref)
	}, func(ctx context.Context, items []playback.Item) error {
		err := ctrl.Add(ctx, items)
		if err != nil {
			return fmt.Errorf("add: %w", err)
		}

		return nil
	})
}

// openFocused opens the album under the cursor in the album detail.
//
// Returns:
//   - tea.Cmd: the command that loads the album's tracks, or nil when there is no source or the
//     cursor is on no loaded album.
func (s *State) openFocused() tea.Cmd {
	album, ok := s.albums.Focused()
	if _, active := s.rt.Lineup.Active(); !active || !ok {
		return nil
	}

	return s.detail.Open(&album)
}
