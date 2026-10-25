// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package tracks

import (
	"context"
	"fmt"

	tea "charm.land/bubbletea/v2"

	"github.com/nicholas-fedor/gofi/internal/playback"
	"github.com/nicholas-fedor/gofi/internal/sources"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/keymap"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/paging"
)

// playLimit is the most tracks enter queues: the track under the cursor and the loaded tracks
// after it, as many as a page holds.
const playLimit = paging.DefaultPageSize

// Key handles a key press while the Tracks view shows: enter plays from the cursor, a adds the
// track under it, A adds that track's album, and the list keys move it. The keys that change the
// source and the source menu key are left to the caller, which also handles the global and
// playback keys before the view sees them. When the active source or generation has changed
// since the view last listed it, the key only lists the new one, so enter never plays from a
// list not seen yet.
//
// Parameters:
//   - key: the key press, as [tea.KeyPressMsg.String] names it.
//   - src: the active source, or nil when there is none.
//
// Returns:
//   - tea.Cmd: the command the key starts, or nil.
//   - bool: whether the key was the view's to handle.
func (s *State) Key(key string, src *Source) (tea.Cmd, bool) {
	if key == "[" || key == "]" || key == keymap.SourceMenu {
		return nil, false
	}

	if s.sync(src) {
		return s.load(), true
	}

	switch key {
	case keymap.Enter:
		return s.play(), true
	case "a":
		return s.add(), true
	case keymap.AddAlbum, keymap.AddAlbumShift:
		return s.addAlbum(src), true
	default:
		length, _ := s.tracks.Length()

		s.pos.Cursor = paging.Moved(s.pos.Cursor, length, s.rows, key)
		s.follow()

		return s.load(), true
	}
}

// add appends the track under the cursor to the queue.
//
// Returns:
//   - tea.Cmd: the add command, or nil when the cursor is on no loaded track.
func (s *State) add() tea.Cmd {
	track, ok := s.tracks.Row(s.pos.Cursor)
	if !ok {
		return nil
	}

	ctrl, items := s.deps.Ctrl, []playback.Item{playback.ItemOf(track)}

	return s.deps.Call(func(ctx context.Context) error { return addAll(ctx, ctrl, items) })
}

// addAlbum appends the album of the track under the cursor to the queue, as A does on a track
// in the Artists view. The album loads from the listed source, and how that went sets the
// source's status.
//
// Parameters:
//   - src: the active source, which lists the album, or nil when there is none.
//
// Returns:
//   - tea.Cmd: the command that loads and adds the album, or nil when the cursor is on no loaded
//     track, the track names no album, or no source is active.
func (s *State) addAlbum(src *Source) tea.Cmd {
	track, ok := s.tracks.Row(s.pos.Cursor)
	if !ok || track.AlbumRef == "" || src == nil {
		return nil
	}

	_, gen := s.deps.Lineup.Generation()
	browser, ref, ctrl := src.Browser, track.AlbumRef, s.deps.Ctrl

	return s.deps.Load(src.Key, gen, func(ctx context.Context) ([]playback.Item, error) {
		return sources.AlbumItems(ctx, browser, ref)
	}, func(ctx context.Context, items []playback.Item) error {
		return addAll(ctx, ctrl, items)
	})
}

// from returns the loaded tracks from a row on as queue items, up to the first row that is not
// loaded.
//
// Parameters:
//   - first: the first row.
//   - limit: the most items to return.
//
// Returns:
//   - []playback.Item: the items in listing order, or nil when the first row is not loaded.
func (s *State) from(first, limit int) []playback.Item {
	var items []playback.Item

	for i := first; i < first+limit; i++ {
		track, ok := s.tracks.Row(i)
		if !ok {
			break
		}

		items = append(items, playback.ItemOf(track))
	}

	return items
}

// play replaces the queue with the track under the cursor and the loaded tracks after it, up to
// playLimit of them or the first track still loading, and plays the first.
//
// Returns:
//   - tea.Cmd: the play command, or nil when the cursor is on no loaded track.
func (s *State) play() tea.Cmd {
	items := s.from(s.pos.Cursor, playLimit)
	if len(items) == 0 {
		return nil
	}

	ctrl := s.deps.Ctrl

	return s.deps.Call(func(ctx context.Context) error {
		err := ctrl.Play(ctx, items, 0)
		if err != nil {
			return fmt.Errorf("play: %w", err)
		}

		return nil
	})
}

// addAll appends items to the queue.
//
// Parameters:
//   - ctx: bounds the controller call.
//   - ctrl: the controller.
//   - items: the items to add.
//
// Returns:
//   - error: the controller's refusal.
func addAll(ctx context.Context, ctrl Controls, items []playback.Item) error {
	err := ctrl.Add(ctx, items)
	if err != nil {
		return fmt.Errorf("add: %w", err)
	}

	return nil
}
