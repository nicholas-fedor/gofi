// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package player

import (
	"time"

	tea "charm.land/bubbletea/v2"

	"github.com/nicholas-fedor/gofi/internal/tui/foundations/canvas"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/layout"
	"github.com/nicholas-fedor/gofi/internal/tui/player/transport"
)

// SeekZone is the progress bar of a player, which a click or a drag seeks along.
//
// It shows only for a track with a length.
type SeekZone struct{}

// SeekDrag is a drag of the progress bar, from the press on the bar to the release.
//
// Its zero value is no drag.
type SeekDrag struct {
	// bar is the progress bar's cells, as the press found them.
	bar layout.Rect
	// pos is the position under the pointer, which the bar shows until the release seeks to it.
	pos time.Duration
	// on reports whether a drag is under way.
	on bool
}

// End ends a drag of the progress bar at the column of the release, and seeks there.
//
// A release without a drag does nothing.
//
// Parameters:
//   - col: the column of the release.
//   - length: the length of the current track.
//   - keys: the transport keys, which seek.
//
// Returns:
//   - tea.Cmd: the seek command, or nil.
func (d *SeekDrag) End(col int, length time.Duration, keys *transport.Keys) tea.Cmd {
	drag := *d
	if !drag.on {
		return nil
	}

	*d = SeekDrag{}

	return keys.Seek(barPosition(&drag.bar, col, length))
}

// Move moves a drag of the progress bar to the column under the pointer, kept within the bar.
//
// Motion without a drag changes nothing.
//
// Parameters:
//   - col: the column under the pointer.
//   - length: the length of the current track.
func (d *SeekDrag) Move(col int, length time.Duration) {
	if !d.on {
		return
	}

	d.pos = barPosition(&d.bar, col, length)
}

// On reports whether a drag is under way.
//
// Returns:
//   - bool: true from the press on the bar to the release.
func (d *SeekDrag) On() bool {
	return d.on
}

// Pos returns the position under the pointer, which the bar shows while the drag is under way.
//
// Returns:
//   - [time.Duration]: the position.
func (d *SeekDrag) Pos() time.Duration {
	return d.pos
}

// Start starts a drag of the progress bar at the cell pressed.
//
// Parameters:
//   - zone: the progress bar's zone.
//   - col: the column pressed.
//   - length: the length of the current track.
func (d *SeekDrag) Start(zone *canvas.Zone, col int, length time.Duration) {
	bar := layout.Rect{Col: zone.Col, Row: zone.Row, Width: zone.Width, Height: zone.Height}

	*d = SeekDrag{bar: bar, pos: barPosition(&bar, col, length), on: true}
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
