// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package tui

import (
	"context"
	"time"

	tea "charm.land/bubbletea/v2"

	"github.com/nicholas-fedor/gofi/internal/ui/tui/canvas"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/layout"
)

// seekZone is the progress bar of a player, which a click or a drag seeks along. It shows only
// for a track with a length, so a radio station has none.
type seekZone struct{}

// seekDrag is a drag of the progress bar, from the press on the bar to the release.
type seekDrag struct {
	// bar is the progress bar's cells, as the press found them.
	bar layout.Rect
	// pos is the position under the pointer, which the bar shows until the release seeks to it.
	pos time.Duration
	// on reports whether a drag is under way.
	on bool
}

// startSeek starts a drag of the progress bar at the cell pressed.
//
// Parameters:
//   - zone: the progress bar's zone.
//   - col: the column pressed.
func (m *Model) startSeek(zone *canvas.Zone, col int) {
	bar := layout.Rect{Col: zone.Col, Row: zone.Row, Width: zone.Width, Height: zone.Height}

	m.pointer.drag = seekDrag{bar: bar, pos: barPosition(&bar, col, m.state.Duration), on: true}
}

// dragSeek moves a drag of the progress bar to the column under the pointer, kept within the
// bar. Motion without a drag changes nothing.
//
// Parameters:
//   - at: where the pointer is.
func (m *Model) dragSeek(at tea.Mouse) {
	if !m.pointer.drag.on {
		return
	}

	m.pointer.drag.pos = barPosition(&m.pointer.drag.bar, at.X, m.state.Duration)
}

// endSeek ends a drag of the progress bar at the column of the release, and seeks there. A
// release without a drag does nothing.
//
// Parameters:
//   - at: where the button was released.
//
// Returns:
//   - tea.Cmd: the seek command, or nil.
func (m *Model) endSeek(at tea.Mouse) tea.Cmd {
	drag := m.pointer.drag
	if !drag.on {
		return nil
	}

	m.pointer.drag = seekDrag{}

	target := barPosition(&drag.bar, at.X, m.state.Duration)

	return m.call(func(ctx context.Context) error { return m.ctrl.Seek(ctx, target) })
}

// barPosition returns the position a column of the progress bar stands for: the position whose
// knob the bar draws in that column. Columns past either end of the bar stand for its ends, and
// the last column stands for a position short of the end, so a seek never ends the track.
//
// Parameters:
//   - bar: the bar's cells.
//   - col: the column.
//   - length: the length of the track.
//
// Returns:
//   - [time.Duration]: the position, from zero to less than length.
func barPosition(bar *layout.Rect, col int, length time.Duration) time.Duration {
	if bar.Width <= 0 {
		return 0
	}

	cell := min(max(col-bar.Col, 0), bar.Width-1)

	return length * time.Duration(cell) / time.Duration(bar.Width)
}
