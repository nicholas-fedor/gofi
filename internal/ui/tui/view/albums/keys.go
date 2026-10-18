// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package albums

import (
	"context"
	"fmt"

	tea "charm.land/bubbletea/v2"

	"github.com/nicholas-fedor/gofi/internal/playback"
	"github.com/nicholas-fedor/gofi/internal/sources"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/keymap"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/paging"
)

// GridKey handles a key press the Albums view takes before the global keys: the view toggle key,
// and while the grid shows, the keys that move between its cards, which move the cursor rather
// than seek.
//
// Parameters:
//   - key: the key press, as [tea.KeyPressMsg.String] names it.
//
// Returns:
//   - tea.Cmd: the commands for the albums the grid shows, or nil.
//   - bool: whether the grid took the key.
func (s *State) GridKey(key string) (tea.Cmd, bool) {
	pages, ok := s.grid.Key(key, s.albums, &s.list)
	if ok {
		s.follow()
	}

	return s.fetch(pages), ok
}

// Key handles a key press of the Albums view's list and grid that the global keys leave: enter
// asks the caller to open the album detail of the album under the cursor, a and A add the album
// to the queue, and the movement keys move the cursor. A key that moves the cursor puts it where
// the user wants it, so it no longer goes back to the album it was on before a scan.
//
// Parameters:
//   - key: the key press, as [tea.KeyPressMsg.String] names it.
//
// Returns:
//   - tea.Cmd: the command the key starts, or nil.
//   - bool: true, since the list is the last to take the keys of the view.
func (s *State) Key(key string) (tea.Cmd, bool) {
	switch key {
	case keymap.Enter:
		return s.open(), true
	case keymap.Add, keymap.AddAlbum, keymap.AddAlbumShift:
		return s.add(), true
	default:
		s.held = ""
		s.list.Cursor = paging.Moved(s.list.Cursor, s.count(), s.rows, key)
		s.follow()

		return s.Load(), true
	}
}

// add loads the tracks of the album under the cursor and appends them to the queue, outside the
// update loop. The load reports how it went for the active source in the current generation.
//
// Returns:
//   - tea.Cmd: the command, or nil when there is no source or the cursor is on no loaded album.
func (s *State) add() tea.Cmd {
	src := s.deps.Active()
	if src == nil {
		return nil
	}

	album, ok := s.albums.Row(s.list.Cursor)
	if !ok {
		return nil
	}

	_, gen := s.deps.Lineup.Generation()
	browser, ref, ctrl := src.Browser, album.Ref, s.deps.Ctrl

	return s.deps.Load(src.Key, gen, func(ctx context.Context) ([]playback.Item, error) {
		return sources.AlbumItems(ctx, browser, ref)
	}, func(ctx context.Context, items []playback.Item) error {
		err := ctrl.Add(ctx, items)
		if err != nil {
			return fmt.Errorf("add: %w", err)
		}

		return nil
	})
}

// open asks the caller to open the album detail of the album under the cursor.
//
// Returns:
//   - tea.Cmd: the command, which delivers an OpenMsg, or nil when there is no source or the
//     cursor is on no loaded album.
func (s *State) open() tea.Cmd {
	album, ok := s.albums.Row(s.list.Cursor)
	if s.deps.Active() == nil || !ok {
		return nil
	}

	return func() tea.Msg { return OpenMsg{Album: album} }
}
