// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package queue

import (
	"context"
	"slices"

	tea "charm.land/bubbletea/v2"

	"github.com/nicholas-fedor/gofi/internal/playback"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/keymap"
)

// Key handles a key press while the Queue view shows. t, shift and up or down pick entries, and
// esc drops them. x removes the entries picked, or the entry under the cursor, and J and K move the
// entry under the cursor and drop the entries picked, whose places move. The other keys are its
// cursor's, as [table.QueueCursor.Key] lists them. Every other key is left to the caller, such as
// the global playback keys.
//
// Parameters:
//   - key: the key press, as [tea.KeyPressMsg.String] names it.
//
// Returns:
//   - tea.Cmd: the controller command the key starts, or nil.
//   - bool: whether the key was the Queue view's to handle.
func (s *State) Key(key, _ string) (tea.Cmd, bool) {
	if s.picked.Key(key, s.cursorEntry, s.moveCursor, s.entriesBetween) {
		return nil, true
	}

	switch key {
	case keymap.Remove:
		if ids := s.pickedIDs(s.rt.State()); len(ids) > 0 {
			s.picked.Clear()

			return s.removeEntries(ids), true
		}
	case keymap.MoveUp, keymap.MoveUpShift, keymap.MoveDown, keymap.MoveDownShift:
		s.picked.Clear()
	default:
		// The cursor takes the key.
	}

	return s.cursor.Key(key)
}

// cursorEntry returns the ID of the entry under the cursor.
//
// Returns:
//   - uint64: the ID, or 0 for an empty queue.
//   - bool: whether the cursor is on an entry.
func (s *State) cursorEntry() (uint64, bool) {
	st := s.rt.State()
	if len(st.Queue) == 0 {
		return 0, false
	}

	return st.Queue[s.cursor.Position(st)].ID, true
}

// entriesBetween returns the IDs of the entries from one entry to another, both included, in play
// order. An entry no longer queued counts from the other.
//
// Parameters:
//   - from: one entry's ID.
//   - to: the other's.
//
// Returns:
//   - []uint64: the IDs, or nil when neither is queued.
func (s *State) entriesBetween(from, to uint64) []uint64 {
	queued := s.rt.State().Queue
	ids := make([]uint64, 0, len(queued))

	for i := range queued {
		ids = append(ids, queued[i].ID)
	}

	low, high := slices.Index(ids, from), slices.Index(ids, to)

	switch {
	case low < 0 && high < 0:
		return nil
	case low < 0:
		low = high
	case high < 0:
		high = low
	default:
		// Both are queued.
	}

	return ids[min(low, high) : max(low, high)+1]
}

// moveCursor moves the cursor as an arrow key does.
//
// Parameters:
//   - key: keymap.Up or keymap.Down.
//
// Returns:
//   - uint64: the ID of the entry the cursor moves to, or 0 for an empty queue.
func (s *State) moveCursor(key string) uint64 {
	s.cursor.Key(key)

	id, _ := s.cursorEntry()

	return id
}

// pickedIDs returns the IDs of the entries the user picked that are still queued, in play order.
//
// Parameters:
//   - st: the playback state whose queue shows.
//
// Returns:
//   - []uint64: the IDs, or nil while none is picked.
func (s *State) pickedIDs(st *playback.State) []uint64 {
	var ids []uint64

	for i := range st.Queue {
		if s.picked.Has(st.Queue[i].ID) {
			ids = append(ids, st.Queue[i].ID)
		}
	}

	return ids
}

// removeEntries removes queue entries in one controller command.
//
// Parameters:
//   - ids: the entries' IDs.
//
// Returns:
//   - tea.Cmd: the command.
func (s *State) removeEntries(ids []uint64) tea.Cmd {
	player := s.rt.Player

	return s.rt.Call(func(ctx context.Context) error { return player.RemoveEntries(ctx, ids) })
}
