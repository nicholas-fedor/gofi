// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package queue

import (
	"context"

	tea "charm.land/bubbletea/v2"

	"github.com/nicholas-fedor/gofi/internal/playback"
	"github.com/nicholas-fedor/gofi/internal/tui/components/paging"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/keymap"
)

// Key handles a key press while the Queue view shows:
//   - enter plays the entry under the cursor.
//   - x removes it.
//   - J and K move it down and up.
//   - c clears the queue but for the current entry.
//   - S shuffles the entries up next.
//   - the list keys move the cursor.
//
// Every other key is left to the caller, such as the global playback keys.
//
// Parameters:
//   - key: the key press, as [tea.KeyPressMsg.String] names it.
//
// Returns:
//   - tea.Cmd: the controller command the key starts, or nil.
//   - bool: whether the key was the Queue view's to handle.
func (s *State) Key(key, _ string) (tea.Cmd, bool) {
	st := s.rt.State()

	switch key {
	case keymap.Enter:
		return s.withEntry(st, s.rt.Player.Jump), true
	case keymap.Remove:
		return s.withEntry(st, s.rt.Player.Remove), true
	case keymap.MoveDown, keymap.MoveDownShift, keymap.MoveDownArrow:
		return s.shift(st, 1), true
	case keymap.MoveUp, keymap.MoveUpShift, keymap.MoveUpArrow:
		return s.shift(st, -1), true
	case keymap.Clear:
		return s.rt.Call(s.rt.Player.Clear), true
	case keymap.ShuffleQueue, keymap.ShuffleQueueShift:
		return s.rt.Call(s.rt.Player.Reshuffle), true
	default:
		if !paging.Moves(key) {
			return nil, false
		}

		s.move(st, key)

		return nil, true
	}
}

// move moves the cursor for a list key and scrolls to keep it in view.
//
// Parameters:
//   - st: the playback state whose queue shows.
//   - key: the list key.
func (s *State) move(st *playback.State, key string) {
	at := paging.Moved(s.Position(st), len(st.Queue), s.rows, key)

	s.place(st, at)

	s.offset = paging.Scrolled(s.offset, at, s.rows, len(st.Queue))
}

// shift moves the entry under the cursor by offset places in the play order. The cursor keeps
// to the entry, so it moves with it once the controller has moved it.
//
// Parameters:
//   - st: the playback state whose queue shows.
//   - offset: how many places to move the entry, negative to move it up.
//
// Returns:
//   - tea.Cmd: the move command, or nil when the queue is empty.
func (s *State) shift(st *playback.State, offset int) tea.Cmd {
	return s.withEntry(st, func(ctx context.Context, id uint64) error { return s.rt.Player.Move(ctx, id, offset) })
}

// withEntry calls fn with the ID of the entry under the cursor, outside the update loop.
//
// Parameters:
//   - st: the playback state whose queue shows.
//   - fn: the controller call, such as Jump or Remove.
//
// Returns:
//   - tea.Cmd: the command, or nil when the queue is empty.
func (s *State) withEntry(st *playback.State, fn func(ctx context.Context, id uint64) error) tea.Cmd {
	if len(st.Queue) == 0 {
		return nil
	}

	at := s.Position(st)
	id := st.Queue[at].ID

	s.place(st, at)

	return s.rt.Call(func(ctx context.Context) error { return fn(ctx, id) })
}
