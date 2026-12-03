// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package queue

import (
	tea "charm.land/bubbletea/v2"

	"github.com/nicholas-fedor/gofi/internal/playback"
	"github.com/nicholas-fedor/gofi/internal/tui/components/caption"
	"github.com/nicholas-fedor/gofi/internal/tui/components/menu"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/canvas"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/keymap"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/style"
	"github.com/nicholas-fedor/gofi/internal/tui/panel/view"
)

// rowZone is a row of the Queue view. A click selects the entry, and a double-click plays it.
// The wheel moves the cursor.
type rowZone struct {
	// Index is the entry's position in play order.
	Index int
}

// toolZone is a button of the Queue view's toolbar that does what its key does.
type toolZone struct {
	// Key is the Queue view's key the button stands for.
	Key string
}

// Click acts on a click of one of the Queue view's zones. A row selects its entry, keeping the
// entries that show where they are. A toolbar button does what its key does.
//
// Parameters:
//   - tag: the tag of the zone the click hit.
//
// Returns:
//   - tea.Cmd: the controller command the click starts, or nil.
//   - bool: whether the zone is the Queue view's.
func (s *State) Click(tag any) (tea.Cmd, bool) {
	switch zone := tag.(type) {
	case rowZone:
		s.cursor.Point(s.rt.State(), zone.Index)

		return nil, true
	case toolZone:
		cmd, _ := s.Key(zone.Key, "")

		return cmd, true
	default:
		return nil, false
	}
}

// Context acts on a right click of a row: it selects the entry, as a click does, and gives its
// title and the queue's entries of its context menu: Play, Move up and Move down, each left out
// where the entry cannot move that way, and Remove.
//
// Parameters:
//   - tag: the tag of the zone the right click hit.
//
// Returns:
//   - view.ContextMenu: the entry's title and the view's own entries of its menu.
//   - tea.Cmd: nil, as selecting an entry starts no command.
//   - bool: whether the zone is an entry's row.
func (s *State) Context(tag any) (view.ContextMenu, tea.Cmd, bool) {
	if _, ok := tag.(view.BackgroundZone); ok {
		return s.background(), nil, true
	}

	zone, ok := tag.(rowZone)
	if !ok {
		return view.ContextMenu{}, nil, false
	}

	st := s.rt.State()
	s.cursor.Point(st, zone.Index)

	row, ok := s.Focused()
	if !ok {
		return view.ContextMenu{}, nil, false
	}

	return view.ContextMenu{
		Title: row.Title(), Entries: view.QueueEntries(s.cursor.Position(st), len(st.Queue)),
		Places: nil,
	}, nil, true
}

// CursorZone returns the tag of the row of the entry under the cursor, whose menu the menu key
// opens.
//
// Returns:
//   - any: the tag, or nil while the cursor is on no row.
func (s *State) CursorZone() any {
	st := s.rt.State()
	if len(st.Queue) == 0 {
		return nil
	}

	return rowZone{Index: s.cursor.Position(st)}
}

// DoubleClick acts on a double-click of one of the Queue view's zones: a row plays its entry, as
// enter does.
//
// Parameters:
//   - tag: the tag of the zone the double-click hit.
//
// Returns:
//   - tea.Cmd: the jump command, or nil.
//   - bool: whether the zone is one the Queue view opens.
func (s *State) DoubleClick(tag any) (tea.Cmd, bool) {
	zone, ok := tag.(rowZone)
	if !ok {
		return nil, false
	}

	s.cursor.Point(s.rt.State(), zone.Index)

	cmd, _ := s.Key(keymap.Enter, "")

	return cmd, true
}

// Scroll acts on a step of the wheel over one of the Queue view's zones: over a row it moves
// the cursor, as the arrow keys do.
//
// Parameters:
//   - tag: the tag of the zone under the pointer.
//   - key: keymap.Up for a step up, or keymap.Down for a step down.
//
// Returns:
//   - tea.Cmd: nil, as the list keys start no command.
//   - bool: whether the zone is one the Queue view scrolls.
func (s *State) Scroll(tag any, key string) (tea.Cmd, bool) {
	if _, ok := tag.(rowZone); !ok {
		return nil, false
	}

	cmd, _ := s.Key(key, "")

	return cmd, true
}

// background returns the Queue view's own menu, for a right click where no entry lies: Shuffle,
// Repeat with the mode r switches to, and Clear, as the toolbar's buttons do.
//
// Returns:
//   - view.ContextMenu: the menu.
func (s *State) background() view.ContextMenu {
	next := playback.NextRepeat(s.rt.State().Repeat)

	return view.ContextMenu{Title: title, Entries: []menu.ContextItem{
		{Ask: nil, Label: caption.ShuffleLabel, Key: keymap.ShuffleQueue},
		{Ask: nil, Label: caption.RepeatLabel + " " + next.String(), Key: keymap.Repeat},
		{Ask: nil, Label: caption.ClearLabel, Key: keymap.Clear},
	}, Places: nil}
}

// markToolbar marks the buttons of the Queue toolbar, which act as their keys do:
//   - shuffle, which shuffles the entries up next.
//   - the repeat mode, which changes it.
//   - clear.
//
// Parameters:
//   - cv: the canvas to mark.
//   - row: the toolbar's row.
//   - col: the column of the first button, or -1 when the toolbar does not show.
//   - toolbar: the buttons and the rule cells between them, in that order.
//   - repeat: the zone of the repeat button, which the caller acts on.
func markToolbar(cv *canvas.Canvas, row, col int, toolbar []style.Segment, repeat any) {
	if col < 0 {
		return
	}

	tags := []any{toolZone{Key: keymap.ShuffleQueue}, nil, repeat, nil, toolZone{Key: keymap.Clear}}

	for i, seg := range toolbar {
		width := canvas.Width(seg.Text)

		if i < len(tags) && tags[i] != nil {
			cv.Mark(col, row, width, 1, tags[i])
		}

		col += width
	}
}
