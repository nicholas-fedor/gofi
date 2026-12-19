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
	// Hover reports whether the zone lifts while the pointer is over it, as rows, tabs and buttons
	// do.
	Hover bool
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

	return Zone{Tag: nil, Cells: layout.Rect{Col: 0, Row: 0, Width: 0, Height: 0}, Hover: false}, false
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
	c.add(Zone{Tag: tag, Cells: layout.Rect{Col: x, Row: y, Width: w, Height: h}, Hover: false})
}

// MarkHover records a zone as [Canvas.Mark] does, for a row, a tab or a button, which lifts while
// the pointer is over it.
//
// Parameters:
//   - x: the left column.
//   - y: the top row.
//   - w: the width in cells.
//   - h: the height in cells.
//   - tag: what the zone does.
func (c *Canvas) MarkHover(x, y, w, h int, tag any) {
	c.add(Zone{Tag: tag, Cells: layout.Rect{Col: x, Row: y, Width: w, Height: h}, Hover: true})
}

// Zones returns the zones marked on the canvas, in the order they were marked.
//
// Returns:
//   - Zones: a copy of the zones.
func (c *Canvas) Zones() Zones {
	return slices.Clone(c.zones)
}

// add records a zone, clipped to the canvas. A zone with no cell on the canvas is not recorded.
//
// Parameters:
//   - zone: the zone, with its cells before clipping.
func (c *Canvas) add(zone Zone) {
	left, top := max(zone.Cells.Col, 0), max(zone.Cells.Row, 0)
	right, bottom := min(zone.Cells.Col+zone.Cells.Width, c.width), min(zone.Cells.Row+zone.Cells.Height, c.height)

	if left >= right || top >= bottom {
		return
	}

	zone.Cells = layout.Rect{Col: left, Row: top, Width: right - left, Height: bottom - top}
	c.zones = append(c.zones, zone)
}
