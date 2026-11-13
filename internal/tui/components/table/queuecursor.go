// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package table

import (
	"context"
	"slices"

	tea "charm.land/bubbletea/v2"

	"github.com/nicholas-fedor/gofi/internal/playback"
	"github.com/nicholas-fedor/gofi/internal/playback/queue"
	"github.com/nicholas-fedor/gofi/internal/tui/components/paging"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/ask"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/keymap"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/layout"
)

// QueuePlayer is the playback controller as the queue's keys drive it.
type QueuePlayer interface {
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

// QueueCursor is a cursor over the queue's entries and the keys that act on the entry under it,
// as the Queue view and the Up next panel share them. It keeps no copy of the queue. Each key
// press takes the latest snapshot.
type QueueCursor struct {
	// player receives the controller calls of the keys.
	player QueuePlayer
	// call turns a controller call into a command that runs outside the update loop.
	call ask.Call
	// state returns the latest playback snapshot.
	state func() *playback.State
	// cursor is the ID of the highlighted entry, so the cursor stays on it while the queue is
	// shuffled or entries above it are removed. It is 0 before the list first opens.
	cursor uint64
	// at is the position of the highlighted entry when the cursor last moved. When the entry
	// leaves the queue, the cursor takes the entry that moved into its place.
	at int
	// offset is the first visible row.
	offset int
	// rows is how many entries the list shows at once.
	rows int
}

// NewQueueCursor returns a cursor on the first entry of a list that has not opened yet.
//
// Parameters:
//   - player: the controller the keys drive.
//   - call: how the controller calls run outside the update loop.
//   - state: returns the latest playback snapshot.
//
// Returns:
//   - *QueueCursor: the cursor.
func NewQueueCursor(player QueuePlayer, call ask.Call, state func() *playback.State) *QueueCursor {
	return &QueueCursor{player: player, call: call, state: state, cursor: 0, at: 0, offset: 0, rows: 0}
}

// Fit takes how many entries the list shows at once.
//
// Parameters:
//   - rows: the entries the list shows, where a negative count shows none.
func (c *QueueCursor) Fit(rows int) {
	c.rows = max(rows, 0)
}

// Key handles a key press while the list has focus:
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
//   - bool: whether the key was the list's to handle.
func (c *QueueCursor) Key(key string) (tea.Cmd, bool) {
	st := c.state()

	switch key {
	case keymap.Enter:
		return c.withEntry(st, c.player.Jump), true
	case keymap.Remove:
		return c.withEntry(st, c.player.Remove), true
	case keymap.MoveDown, keymap.MoveDownShift, keymap.MoveDownArrow:
		return c.shift(st, 1), true
	case keymap.MoveUp, keymap.MoveUpShift, keymap.MoveUpArrow:
		return c.shift(st, -1), true
	case keymap.Clear:
		return c.call(c.player.Clear), true
	case keymap.ShuffleQueue, keymap.ShuffleQueueShift:
		return c.call(c.player.Reshuffle), true
	default:
		if !paging.Moves(key) {
			return nil, false
		}

		c.move(st, key)

		return nil, true
	}
}

// Open puts the cursor on the playing entry, or on the first entry when nothing plays. It
// scrolls so the cursor sits in the middle of the list where the queue allows.
func (c *QueueCursor) Open() {
	st := c.state()
	at := max(st.Index(), 0)

	c.place(st, at)

	c.offset = min(max(at-c.rows/layout.Halves, 0), max(len(st.Queue)-c.rows, 0))
}

// Point puts the cursor on an entry a click picked, keeping the entries that show where they
// are.
//
// Parameters:
//   - st: the playback state whose queue shows.
//   - at: the entry's position in play order.
func (c *QueueCursor) Point(st *playback.State, at int) {
	c.offset = c.Top(st, c.rows)
	c.place(st, at)
}

// Position returns where the cursor is in the queue: at its entry while the entry is queued,
// or else at the position it last had, kept within the queue.
//
// Parameters:
//   - st: the playback state whose queue shows.
//
// Returns:
//   - int: the cursor position, or 0 when the queue is empty.
func (c *QueueCursor) Position(st *playback.State) int {
	at := slices.IndexFunc(st.Queue, func(e queue.Entry) bool { return e.ID == c.cursor })
	if at >= 0 {
		return at
	}

	return max(min(c.at, len(st.Queue)-1), 0)
}

// Top returns the first entry the list shows: the one that keeps the cursor in view, with no
// blank rows below the last entry.
//
// Parameters:
//   - st: the playback state whose queue shows.
//   - visible: how many entries the list shows.
//
// Returns:
//   - int: the position of the first visible entry.
func (c *QueueCursor) Top(st *playback.State, visible int) int {
	return paging.Scrolled(c.offset, c.Position(st), visible, len(st.Queue))
}

// move moves the cursor for a list key and scrolls to keep it in view.
//
// Parameters:
//   - st: the playback state whose queue shows.
//   - key: the list key.
func (c *QueueCursor) move(st *playback.State, key string) {
	at := paging.Moved(c.Position(st), len(st.Queue), c.rows, key)

	c.place(st, at)

	c.offset = paging.Scrolled(c.offset, at, c.rows, len(st.Queue))
}

// place puts the cursor on the entry at a position.
//
// Parameters:
//   - st: the playback state whose queue shows.
//   - at: the position, which an empty queue leaves without an entry.
func (c *QueueCursor) place(st *playback.State, at int) {
	c.at, c.cursor = at, 0

	if at < len(st.Queue) {
		c.cursor = st.Queue[at].ID
	}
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
func (c *QueueCursor) shift(st *playback.State, offset int) tea.Cmd {
	return c.withEntry(st, func(ctx context.Context, id uint64) error { return c.player.Move(ctx, id, offset) })
}

// withEntry calls fn with the ID of the entry under the cursor, outside the update loop.
//
// Parameters:
//   - st: the playback state whose queue shows.
//   - fn: the controller call, such as Jump or Remove.
//
// Returns:
//   - tea.Cmd: the command, or nil when the queue is empty.
func (c *QueueCursor) withEntry(st *playback.State, fn func(ctx context.Context, id uint64) error) tea.Cmd {
	if len(st.Queue) == 0 {
		return nil
	}

	at := c.Position(st)
	id := st.Queue[at].ID

	c.place(st, at)

	return c.call(func(ctx context.Context) error { return fn(ctx, id) })
}
