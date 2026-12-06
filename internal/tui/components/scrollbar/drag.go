// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package scrollbar

import (
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/canvas"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/layout"
)

// To is the window a press or a drag on a scrollbar asks its list to show.
type To struct {
	// ID names the list, as its [Bar] did.
	ID any
	// First is the first row to show.
	First int
	// Visible is how many rows show.
	Visible int
}

// Drag follows a press on a scrollbar until its release. A press on the thumb grabs it where it
// was pressed. A press elsewhere on the track jumps, so the thumb is centered under the pointer and
// grabbed there. Moving the pointer then keeps the grabbed cell under it.
type Drag struct {
	// zone is the bar as the press found it.
	zone Zone
	// track is the bar's cells.
	track layout.Rect
	// grab is the cell of the thumb under the pointer, counted from the thumb's top.
	grab int
	// row is the pointer's last row.
	row int
	// on reports whether a drag is under way.
	on bool
}

// End ends the drag, as the release of the button does.
func (d *Drag) End() {
	*d = Drag{}
}

// Move follows the pointer while a drag is under way.
//
// Parameters:
//   - row: the pointer's row.
//
// Returns:
//   - To: the window to show.
//   - bool: whether a drag is under way and the pointer reached another row.
func (d *Drag) Move(row int) (To, bool) {
	if !d.on || row == d.row {
		return To{ID: nil, First: 0, Visible: 0}, false
	}

	d.row = row

	return d.to(row), true
}

// On reports whether a drag is under way.
//
// Returns:
//   - bool: whether it is.
func (d *Drag) On() bool {
	return d.on
}

// Start starts a drag with a press on a scrollbar.
//
// Parameters:
//   - zone: the zone pressed, whose tag is a [Zone].
//   - row: the pointer's row.
//
// Returns:
//   - To: the window to show, which a press on the thumb leaves as it is.
//   - bool: whether the zone is a scrollbar's.
func (d *Drag) Start(zone *canvas.Zone, row int) (To, bool) {
	bar, ok := zone.Tag.(Zone)
	if !ok {
		return To{ID: nil, First: 0, Visible: 0}, false
	}

	track := zone.Cells
	top, length := thumb(track.Height, bar.First, bar.Visible, bar.Total)

	grab := row - track.Row - top
	if grab >= 0 && grab < length {
		*d = Drag{zone: bar, track: track, grab: grab, row: row, on: true}

		return To{ID: bar.ID, First: bar.First, Visible: bar.Visible}, true
	}

	*d = Drag{zone: bar, track: track, grab: length / layout.Halves, row: row, on: true}

	return d.to(row), true
}

// to returns the window that shows with the grabbed cell of the thumb on a row.
//
// Parameters:
//   - row: the pointer's row.
//
// Returns:
//   - To: the window.
func (d *Drag) to(row int) To {
	first := firstAt(&d.zone, d.track.Height, row-d.track.Row-d.grab)

	return To{ID: d.zone.ID, First: first, Visible: d.zone.Visible}
}
