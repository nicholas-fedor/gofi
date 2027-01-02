// Copyright (c) Nicholas Fedor 2027 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package upnext

import (
	"context"
	"slices"

	tea "charm.land/bubbletea/v2"

	"github.com/nicholas-fedor/gofi/internal/playback"
	"github.com/nicholas-fedor/gofi/internal/playback/queue"
	"github.com/nicholas-fedor/gofi/internal/tui/components/paging"
	"github.com/nicholas-fedor/gofi/internal/tui/components/scrollbar"
	"github.com/nicholas-fedor/gofi/internal/tui/components/table"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/ask"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/keymap"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/layout"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/style"
)

// Jumper is the playback controller as the up next entries play.
type Jumper interface {
	// Jump plays the queue entry with id.
	Jump(ctx context.Context, id uint64) error
}

// Panel is the up next entries' state and keys, in the Up next panel of wide windows and in the
// queue above the Mini player.
//
// The Up next panel takes the Queue view's keys through its own [table.QueueCursor] while it has
// focus, and the wheel scrolls it. The Mini player's queue moves its own cursor over the entries
// after the current one.
type Panel struct {
	// ctrl plays an entry.
	ctrl Jumper
	// list is the cursor of the Up next panel while it has focus, with the keys that act on the
	// entry under it.
	list *table.QueueCursor
	// call turns a controller call into a command that reports its failure.
	call ask.Call
	// scroll is how far the wheel has scrolled the Up next panel.
	scroll scrollOffset
	// cursor is the highlighted row of the Mini player's queue.
	cursor int
}

// RowZone is a row of the Mini player's queue.
type RowZone struct {
	// Index is the entry's position in the up next list.
	Index int
}

// PanelZone is an entry of the Up next panel of wide windows.
type PanelZone struct {
	// ID is the entry's ID in the queue.
	ID uint64
	// Rows is how many entries the panel shows, which bounds how far the wheel scrolls it.
	Rows int
}

// New returns the up next entries' state, with the Up next panel following the current entry and
// the Mini player's cursor on the first entry up next.
//
// Parameters:
//   - list: the Up next panel's cursor over the queue.
//   - ctrl: the controller, which plays an entry.
//   - call: turns a controller call into a command that reports its failure.
//
// Returns:
//   - *Panel: the state.
func New(list *table.QueueCursor, ctrl Jumper, call ask.Call) *Panel {
	return &Panel{ctrl: ctrl, list: list, call: call, scroll: scrollOffset{anchor: 0, shift: 0}, cursor: 0}
}

// entryAt returns the position of a queue entry in play order.
//
// Parameters:
//   - st: the playback state whose queue is shown.
//   - id: the entry's ID in the queue.
//
// Returns:
//   - int: the position, or -1 when the entry is not queued.
func entryAt(st *playback.State, id uint64) int {
	return slices.IndexFunc(st.Queue, func(e queue.Entry) bool { return e.ID == id })
}

// panelRows returns how many entries the Up next panel shows inside its border.
//
// Parameters:
//   - height: the window height.
//
// Returns:
//   - int: the rows.
func panelRows(height int) int {
	return layout.PanelHeight(height) - style.BorderCells
}

// Clamp keeps the Mini player's cursor on an entry up next as the queue changes.
//
// Parameters:
//   - count: how many entries are up next.
func (p *Panel) Clamp(count int) {
	p.cursor = min(p.cursor, max(count-1, 0))
}

// Context puts the Up next panel's cursor on the entry a right click hit and gives what its
// context menu needs.
//
// Parameters:
//   - st: the playback state whose queue is shown.
//   - id: the entry's ID in the queue.
//
// Returns:
//   - queue.Item: the entry's item.
//   - int: the entry's position in play order.
//   - bool: whether the entry is still queued.
func (p *Panel) Context(st *playback.State, id uint64) (queue.Item, int, bool) {
	at := entryAt(st, id)
	if at < 0 {
		return queue.Item{}, 0, false
	}

	p.list.Point(st, at)

	return st.Queue[at].Item, at, true
}

// Cursor returns the highlighted row of the Mini player's queue.
//
// Returns:
//   - int: the position of the highlighted entry among the entries up next.
func (p *Panel) Cursor() int {
	return p.cursor
}

// CursorEntry returns the ID of the entry under the Up next panel's cursor.
//
// Parameters:
//   - st: the playback state whose queue is shown.
//
// Returns:
//   - uint64: the entry's ID in the queue.
//   - bool: whether the queue has an entry.
func (p *Panel) CursorEntry(st *playback.State) (uint64, bool) {
	if len(st.Queue) == 0 {
		return 0, false
	}

	return st.Queue[p.list.Position(st)].ID, true
}

// FocusKey handles a key press while the Up next panel has focus, and the key of an entry chosen
// from its context menu.
//
// Its keys are the Queue view's, as [table.QueueCursor.Key] lists them, and the panel scrolls to
// show the cursor.
//
// Parameters:
//   - key: the key press.
//   - height: the window height.
//   - st: the playback state whose queue is shown.
//
// Returns:
//   - tea.Cmd: the controller command the key starts, or nil.
//   - bool: whether the key was the panel's to handle.
func (p *Panel) FocusKey(key string, height int, st *playback.State) (tea.Cmd, bool) {
	p.list.Fit(panelRows(height))

	cmd, ok := p.list.Key(key)
	if ok {
		p.reveal(height, st)
	}

	return cmd, ok
}

// FocusedLook returns how the Up next panel shows beyond its queue while it has focus.
//
// Parameters:
//   - st: the playback state whose queue is shown.
//
// Returns:
//   - Look: the panel's scroll, and its cursor's position.
func (p *Panel) FocusedLook(st *playback.State) Look {
	return Look{scroll: p.scroll, Cursor: p.list.Position(st)}
}

// JumpTo plays a queue entry.
//
// Parameters:
//   - id: the entry's ID.
//
// Returns:
//   - tea.Cmd: the jump command.
func (p *Panel) JumpTo(id uint64) tea.Cmd {
	ctrl := p.ctrl

	return p.call(func(ctx context.Context) error { return ctrl.Jump(ctx, id) })
}

// Look returns how the Up next panel shows beyond its queue while it has no focus.
//
// Returns:
//   - Look: the panel's scroll, with no cursor.
func (p *Panel) Look() Look {
	return Look{scroll: p.scroll, Cursor: -1}
}

// MiniKey handles the keys of the Mini player's queue.
//
// enter plays the entry under the cursor, and the list keys move the cursor.
//
// Parameters:
//   - key: the key press.
//   - st: the playback state whose queue is shown.
//
// Returns:
//   - tea.Cmd: the jump command for enter, or nil.
func (p *Panel) MiniKey(key string, st *playback.State) tea.Cmd {
	if key == keymap.Enter {
		return p.jump(st)
	}

	p.cursor = paging.Moved(p.cursor, len(st.UpNext()), 0, key)

	return nil
}

// OpenFocus puts the Up next panel's cursor on the current entry as the panel takes focus, and
// scrolls the panel to show it.
//
// Parameters:
//   - height: the window height.
//   - st: the playback state whose queue is shown.
func (p *Panel) OpenFocus(height int, st *playback.State) {
	p.list.Open()
	p.reveal(height, st)
}

// Point puts the Up next panel's cursor on the entry a click hit. An entry no longer queued
// leaves the cursor where it is.
//
// Parameters:
//   - st: the playback state whose queue is shown.
//   - id: the entry's ID in the queue.
func (p *Panel) Point(st *playback.State, id uint64) {
	if at := entryAt(st, id); at >= 0 {
		p.list.Point(st, at)
	}
}

// ScrollTo shows the window a press or a drag on the Up next panel's scrollbar selects, until
// another entry becomes current.
//
// Parameters:
//   - to: the window.
//   - st: the playback state whose queue is shown.
//
// Returns:
//   - bool: whether the scrollbar is the panel's.
func (p *Panel) ScrollTo(to scrollbar.To, st *playback.State) bool {
	if _, ok := to.ID.(panelBar); !ok {
		return false
	}

	p.scroll.hold(st, to.Visible, to.First)

	return true
}

// SetCursor highlights a row of the Mini player's queue.
//
// Parameters:
//   - at: the position of the entry among the entries up next.
func (p *Panel) SetCursor(at int) {
	p.cursor = at
}

// Wheel scrolls the Up next panel's entries 3 rows for a step of the wheel.
//
// Parameters:
//   - rows: how many entries the panel shows.
//   - key: keymap.Up for a step up, or keymap.Down for a step down.
//   - st: the playback state whose queue is shown.
func (p *Panel) Wheel(rows int, key string, st *playback.State) {
	p.scroll.step(st, rows, key)
}

// jump plays the entry under the Mini player's cursor.
//
// Parameters:
//   - st: the playback state whose queue is shown.
//
// Returns:
//   - tea.Cmd: the jump command, or nil when no entry is up next.
func (p *Panel) jump(st *playback.State) tea.Cmd {
	next := st.UpNext()
	if p.cursor >= len(next) {
		return nil
	}

	return p.JumpTo(next[p.cursor].ID)
}

// reveal scrolls the Up next panel so the entry under its cursor shows.
//
// Parameters:
//   - height: the window height.
//   - st: the playback state whose queue is shown.
func (p *Panel) reveal(height int, st *playback.State) {
	p.scroll.reveal(st, panelRows(height), p.list.Position(st))
}
