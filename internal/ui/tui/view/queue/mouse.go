// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package queue

import (
	tea "charm.land/bubbletea/v2"

	"github.com/nicholas-fedor/gofi/internal/playback"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/canvas"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/keymap"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/style"
)

// RowZone is a row of the Queue view. A click selects the entry, a double-click plays it, and
// the wheel moves the cursor.
type RowZone struct {
	// Index is the entry's position in play order.
	Index int
}

// ToolZone is a button of the Queue view's toolbar that does what its key does.
type ToolZone struct {
	// Key is the Queue view's key the button stands for.
	Key string
}

// Zones are the zones of the parts of the Queue panel whose clicks the caller acts on.
type Zones struct {
	// Repeat is the zone of the toolbar's repeat button, which changes the repeat mode as the
	// playback key does.
	Repeat any
}

// Click acts on a click of one of the Queue view's zones: a row selects its entry, keeping the
// entries that show where they are, and a toolbar button does what its key does.
//
// Parameters:
//   - tag: the tag of the zone the click hit.
//   - st: the playback state whose queue shows.
//
// Returns:
//   - tea.Cmd: the controller command the click starts, or nil.
//   - bool: whether the zone is the Queue view's.
func (s *State) Click(tag any, st *playback.State) (tea.Cmd, bool) {
	switch zone := tag.(type) {
	case RowZone:
		s.point(st, zone.Index)

		return nil, true
	case ToolZone:
		cmd, _ := s.Key(zone.Key, st)

		return cmd, true
	default:
		return nil, false
	}
}

// DoubleClick acts on a double-click of one of the Queue view's zones: a row plays its entry, as
// enter does.
//
// Parameters:
//   - tag: the tag of the zone the double-click hit.
//   - st: the playback state whose queue shows.
//
// Returns:
//   - tea.Cmd: the jump command, or nil.
//   - bool: whether the zone is one the Queue view opens.
func (s *State) DoubleClick(tag any, st *playback.State) (tea.Cmd, bool) {
	zone, ok := tag.(RowZone)
	if !ok {
		return nil, false
	}

	s.point(st, zone.Index)

	cmd, _ := s.Key(keymap.Enter, st)

	return cmd, true
}

// Scroll acts on a step of the wheel over one of the Queue view's zones: over a row it moves
// the cursor, as the arrow keys do.
//
// Parameters:
//   - tag: the tag of the zone under the pointer.
//   - key: keymap.Up for a step up, or keymap.Down for a step down.
//   - st: the playback state whose queue shows.
//
// Returns:
//   - tea.Cmd: nil, as the list keys start no command.
//   - bool: whether the zone is one the Queue view scrolls.
func (s *State) Scroll(tag any, key string, st *playback.State) (tea.Cmd, bool) {
	if _, ok := tag.(RowZone); !ok {
		return nil, false
	}

	cmd, _ := s.Key(key, st)

	return cmd, true
}

// point puts the cursor on an entry a click picked, keeping the entries that show where they
// are.
//
// Parameters:
//   - st: the playback state whose queue shows.
//   - at: the entry's position in play order.
func (s *State) point(st *playback.State, at int) {
	s.offset = s.top(st, s.rows)
	s.place(st, at)
}

// markToolbar marks the buttons of the Queue toolbar: shuffle, which shuffles the entries up
// next, the repeat mode, which changes it, and clear, as their keys do.
//
// Parameters:
//   - cv: the canvas to mark.
//   - row: the toolbar's row.
//   - col: the column of the first button, or -1 when the toolbar does not show.
//   - toolbar: the buttons and the rules between them, as toolbarSegments returns them.
//   - zones: the zones the caller acts on, which hold the repeat button's.
func markToolbar(cv *canvas.Canvas, row, col int, toolbar []style.Segment, zones *Zones) {
	if col < 0 {
		return
	}

	tags := []any{ToolZone{Key: shuffleKey}, nil, zones.Repeat, nil, ToolZone{Key: clearKey}}

	for i, seg := range toolbar {
		width := canvas.Width(seg.Text)

		if i < len(tags) && tags[i] != nil {
			cv.Mark(col, row, width, 1, tags[i])
		}

		col += width
	}
}
