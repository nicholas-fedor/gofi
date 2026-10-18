// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package albumdetail

import (
	"context"
	"fmt"

	tea "charm.land/bubbletea/v2"

	"github.com/nicholas-fedor/gofi/internal/playback"
	"github.com/nicholas-fedor/gofi/internal/sources"
)

// addAlbum appends every track of the album to the queue.
//
// Returns:
//   - tea.Cmd: the add command, or nil while no track has loaded.
func (s *State) addAlbum() tea.Cmd {
	if len(s.list.Tracks) == 0 {
		return nil
	}

	return s.add(sources.QueueItems(s.list.Tracks))
}

// addTrack appends the track under the cursor to the queue.
//
// Returns:
//   - tea.Cmd: the add command, or nil while no track has loaded.
func (s *State) addTrack() tea.Cmd {
	if len(s.list.Tracks) == 0 {
		return nil
	}

	at := s.list.Pos.Cursor

	return s.add(sources.QueueItems(s.list.Tracks)[at : at+1])
}

// add appends items to the queue.
//
// Parameters:
//   - items: the items.
//
// Returns:
//   - tea.Cmd: the add command.
func (s *State) add(items []playback.Item) tea.Cmd {
	ctrl := s.deps.Ctrl

	return s.deps.Call(func(ctx context.Context) error {
		err := ctrl.Add(ctx, items)
		if err != nil {
			return fmt.Errorf("add: %w", err)
		}

		return nil
	})
}

// play replaces the queue with the album and plays it from the track under the cursor.
//
// Returns:
//   - tea.Cmd: the play command, or nil while no track has loaded.
func (s *State) play() tea.Cmd {
	if len(s.list.Tracks) == 0 {
		return nil
	}

	items, start, ctrl := sources.QueueItems(s.list.Tracks), s.list.Pos.Cursor, s.deps.Ctrl

	return s.deps.Call(func(ctx context.Context) error {
		err := ctrl.Play(ctx, items, start)
		if err != nil {
			return fmt.Errorf("play: %w", err)
		}

		return nil
	})
}
