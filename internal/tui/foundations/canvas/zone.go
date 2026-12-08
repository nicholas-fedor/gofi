// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package canvas

import (
	"slices"

	"github.com/nicholas-fedor/gofi/internal/tui/foundations/layout"
)

// Zone is a rectangle of a canvas that the pointer can hit, with a tag that says what hitting it
// does.
type Zone struct {
	// Tag says what the zone does. The canvas keeps it without reading it.
	Tag any
	// Cells is the rectangle the zone covers.
	Cells layout.Rect
}

// Zones are the zones of one frame, in the order they were marked.
type Zones []Zone

// At returns the zone that contains a cell. Zones marked later lie over the zones marked before
// them, as text drawn later covers the text under it. At returns the last zone marked that
// contains the cell.
//
// Parameters:
//   - col: the column of the cell.
//   - row: the row of the cell.
//
// Returns:
//   - Zone: the zone.
//   - bool: false when no zone contains the cell.
func (z Zones) At(col, row int) (Zone, bool) {
	for _, zone := range slices.Backward(z) {
		if zone.Cells.Holds(col, row) {
			return zone, true
		}
	}

	return Zone{Tag: nil, Cells: layout.Rect{Col: 0, Row: 0, Width: 0, Height: 0}}, false
}

// Mark records a zone over a rectangle, clipped to the canvas. The pointer then hits only what
// shows. A rectangle with no cell on the canvas records nothing.
//
// Parameters:
//   - x: the left column.
//   - y: the top row.
//   - w: the width in cells.
//   - h: the height in cells.
//   - tag: what the zone does.
func (c *Canvas) Mark(x, y, w, h int, tag any) {
	left, top := max(x, 0), max(y, 0)
	right, bottom := min(x+w, c.width), min(y+h, c.height)

	if left >= right || top >= bottom {
		return
	}

	cells := layout.Rect{Col: left, Row: top, Width: right - left, Height: bottom - top}

	c.zones = append(c.zones, Zone{Tag: tag, Cells: cells})
}

// Zones returns the zones marked on the canvas, in the order they were marked.
//
// Returns:
//   - Zones: a copy of the zones.
func (c *Canvas) Zones() Zones {
	return slices.Clone(c.zones)
}
