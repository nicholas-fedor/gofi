// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package tui

import (
	"context"
	"slices"

	tea "charm.land/bubbletea/v2"

	"github.com/nicholas-fedor/gofi/internal/playback"
)

// queueControls is the part of the playback controller the Queue view drives.
type queueControls interface {
	// Jump plays the queue entry with id.
	Jump(ctx context.Context, id uint64) error
	// Remove deletes the queue entry with id.
	Remove(ctx context.Context, id uint64) error
	// Move moves the queue entry with id by offset places in the play order.
	Move(ctx context.Context, id uint64, offset int) error
	// Clear removes every queue entry except the current one.
	Clear(ctx context.Context) error
	// Reshuffle shuffles the entries up next once.
	Reshuffle(ctx context.Context) error
}

// queueState is the state of the Queue view: the cursor, the scroll position and the way to the
// controller. It keeps no copy of the queue. Each draw and key press takes the latest snapshot.
type queueState struct {
	// ctrl receives the commands of the view's keys.
	ctrl queueControls
	// call runs a controller call outside the update loop.
	call callFunc
	// gone reports which entries their source found cannot play, or is nil.
	gone goneFunc
	// cursor is the ID of the highlighted entry, so the cursor stays on it while the queue is
	// shuffled or entries above it are removed. It is 0 before the view first opens.
	cursor uint64
	// at is the position of the highlighted entry when the cursor last moved. When the entry
	// leaves the queue, the cursor takes the entry that moved into its place.
	at int
	// offset is the first visible row.
	offset int
	// rows is how many entries the list shows at once.
	rows int
}

// Keys of the Queue view, from the keymap board. A terminal that reports the shift key names a
// shifted letter as shift and the letter, such as shift+s, so each shifted key has both names.
const (
	// queueRemoveKey removes the entry under the cursor.
	queueRemoveKey = "x"
	// queueClearKey removes every entry but the current one.
	queueClearKey = "c"
	// queueShuffleKey shuffles the entries up next once.
	queueShuffleKey = "S"
	// queueShuffleShiftKey is queueShuffleKey as a terminal that reports the shift key names it.
	queueShuffleShiftKey = "shift+s"
	// queueDownKey moves the entry under the cursor one place down.
	queueDownKey = "J"
	// queueDownShiftKey is queueDownKey as a terminal that reports the shift key names it.
	queueDownShiftKey = "shift+j"
	// queueDownArrowKey moves the entry under the cursor one place down, as J does.
	queueDownArrowKey = "shift+down"
	// queueUpKey moves the entry under the cursor one place up.
	queueUpKey = "K"
	// queueUpShiftKey is queueUpKey as a terminal that reports the shift key names it.
	queueUpShiftKey = "shift+k"
	// queueUpArrowKey moves the entry under the cursor one place up, as K does.
	queueUpArrowKey = "shift+up"
)

// The playback controller has every method the Queue view calls.
var _ queueControls = (*playback.Controller)(nil)

// newQueueState returns the state of a Queue view that has not opened yet.
//
// Parameters:
//   - ctrl: the controller the view's keys drive.
//   - call: runs a controller call outside the update loop and reports its failure.
//
// Returns:
//   - *queueState: the state, with the cursor on the first entry.
func newQueueState(ctrl queueControls, call callFunc) *queueState {
	return &queueState{ctrl: ctrl, call: call, gone: nil, cursor: 0, at: 0, offset: 0, rows: 0}
}

// fit takes how many entries a list without a header shows at once, such as the Up next panel.
//
// Parameters:
//   - rows: the entries the list shows.
func (s *queueState) fit(rows int) {
	s.rows = max(rows, 0)
}

// key handles a key press while the Queue view shows. Enter plays the entry under the cursor,
// x removes it, J and K move it down and up, c clears the queue but for the current entry, S
// shuffles the entries up next, and the list keys move the cursor. Every other key is left to
// the caller, such as the global playback keys.
//
// Parameters:
//   - key: the key press, as [tea.KeyPressMsg.String] names it.
//   - st: the playback state whose queue shows.
//
// Returns:
//   - tea.Cmd: the controller command the key starts, or nil.
//   - bool: whether the key was the Queue view's to handle.
func (s *queueState) key(key string, st *playback.State) (tea.Cmd, bool) {
	switch key {
	case enterKey:
		return s.withEntry(st, s.ctrl.Jump), true
	case queueRemoveKey:
		return s.withEntry(st, s.ctrl.Remove), true
	case queueDownKey, queueDownShiftKey, queueDownArrowKey:
		return s.shift(st, 1), true
	case queueUpKey, queueUpShiftKey, queueUpArrowKey:
		return s.shift(st, -1), true
	case queueClearKey:
		return s.call(s.ctrl.Clear), true
	case queueShuffleKey, queueShuffleShiftKey:
		return s.call(s.ctrl.Reshuffle), true
	default:
		if !listMoves(key) {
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
func (s *queueState) move(st *playback.State, key string) {
	at := moved(s.position(st), len(st.Queue), s.rows, key)

	s.place(st, at)

	s.offset = scrolled(s.offset, at, s.rows, len(st.Queue))
}

// open puts the cursor on the playing entry, or on the first entry when nothing plays, and
// scrolls so the cursor sits in the middle of the list where the queue allows.
//
// Parameters:
//   - st: the playback state whose queue shows.
func (s *queueState) open(st *playback.State) {
	at := max(st.Index(), 0)

	s.place(st, at)

	s.offset = min(max(at-s.rows/halves, 0), max(len(st.Queue)-s.rows, 0))
}

// place puts the cursor on the entry at a position.
//
// Parameters:
//   - st: the playback state whose queue shows.
//   - at: the position, which an empty queue leaves without an entry.
func (s *queueState) place(st *playback.State, at int) {
	s.at, s.cursor = at, 0

	if at < len(st.Queue) {
		s.cursor = st.Queue[at].ID
	}
}

// position returns where the cursor is in the queue: at its entry while the entry is queued,
// or else at the position it last had, kept within the queue.
//
// Parameters:
//   - st: the playback state whose queue shows.
//
// Returns:
//   - int: the cursor position, or 0 when the queue is empty.
func (s *queueState) position(st *playback.State) int {
	at := slices.IndexFunc(st.Queue, func(e playback.Entry) bool { return e.ID == s.cursor })
	if at >= 0 {
		return at
	}

	return max(min(s.at, len(st.Queue)-1), 0)
}

// resize takes the height of the panel the view draws in.
//
// Parameters:
//   - height: the panel height, border included.
func (s *queueState) resize(height int) {
	s.rows = max(height-borderCells-headerRows, 0)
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
func (s *queueState) shift(st *playback.State, offset int) tea.Cmd {
	return s.withEntry(st, func(ctx context.Context, id uint64) error { return s.ctrl.Move(ctx, id, offset) })
}

// withEntry calls fn with the ID of the entry under the cursor, outside the update loop.
//
// Parameters:
//   - st: the playback state whose queue shows.
//   - fn: the controller call, such as Jump or Remove.
//
// Returns:
//   - tea.Cmd: the command, or nil when the queue is empty.
func (s *queueState) withEntry(st *playback.State, fn func(ctx context.Context, id uint64) error) tea.Cmd {
	if len(st.Queue) == 0 {
		return nil
	}

	at := s.position(st)
	id := st.Queue[at].ID

	s.place(st, at)

	return s.call(func(ctx context.Context) error { return fn(ctx, id) })
}
