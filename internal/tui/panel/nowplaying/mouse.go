// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package nowplaying

import (
	"context"
	"fmt"

	tea "charm.land/bubbletea/v2"

	"github.com/nicholas-fedor/gofi/internal/tui/foundations/canvas"
)

// upNextZone is an entry of the up next list. A double-click plays it.
type upNextZone struct {
	// ID is the entry's ID in the queue.
	ID uint64
}

// Click acts on a click, which no zone of the Now playing view takes.
//
// Parameters:
//   - tag: unused.
//
// Returns:
//   - tea.Cmd: nil.
//   - bool: always false.
func (s *State) Click(any) (tea.Cmd, bool) {
	return nil, false
}

// DoubleClick acts on a double-click of an entry of the up next list: it plays the entry.
//
// Parameters:
//   - tag: the tag of the zone the double-click hit.
//
// Returns:
//   - tea.Cmd: the jump to the entry, or nil.
//   - bool: whether the zone is an entry of the list.
func (s *State) DoubleClick(tag any) (tea.Cmd, bool) {
	zone, ok := tag.(upNextZone)
	if !ok {
		return nil, false
	}

	ctrl := s.rt.Player

	return s.rt.Call(func(ctx context.Context) error {
		err := ctrl.Jump(ctx, zone.ID)
		if err != nil {
			return fmt.Errorf("play next: %w", err)
		}

		return nil
	}), true
}

// Scroll acts on a step of the wheel, which no zone of the Now playing view takes.
//
// Parameters:
//   - tag: unused.
//   - key: unused.
//
// Returns:
//   - tea.Cmd: nil.
//   - bool: always false.
func (s *State) Scroll(any, string) (tea.Cmd, bool) {
	return nil, false
}

// markUpNext marks a row of the up next list from col to end with the entry's zone.
//
// Parameters:
//   - cv: the canvas to mark.
//   - col: the first column of the row.
//   - end: the column just right of the row.
//   - row: the canvas row.
//   - id: the entry's ID in the queue.
func markUpNext(cv *canvas.Canvas, col, end, row int, id uint64) {
	if end > col {
		cv.Mark(col, row, end-col, 1, upNextZone{ID: id})
	}
}
