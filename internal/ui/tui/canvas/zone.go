// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package canvas

import "slices"

// Zone is a rectangle of a canvas that the pointer can hit, with a tag that says what hitting it
// does.
type Zone struct {
	// Tag says what the zone does. The canvas keeps it without reading it.
	Tag any
	// Col is the left column.
	Col int
	// Row is the top row.
	Row int
	// Width is the width in cells.
	Width int
	// Height is the height in cells.
	Height int
}

// Zones are the zones of one frame, in the order they were marked.
type Zones []Zone

// At returns the zone that holds a cell. Zones marked later lie over the zones marked before
// them, as text drawn later covers the text under it. So the last zone that holds the cell wins.
//
// Parameters:
//   - col: the column of the cell.
//   - row: the row of the cell.
//
// Returns:
//   - Zone: the zone.
//   - bool: false when no zone holds the cell.
func (z Zones) At(col, row int) (Zone, bool) {
	for i := len(z) - 1; i >= 0; i-- {
		if z[i].Holds(col, row) {
			return z[i], true
		}
	}

	return Zone{Tag: nil, Col: 0, Row: 0, Width: 0, Height: 0}, false
}

// Holds reports whether the zone covers a cell.
//
// Parameters:
//   - col: the column of the cell.
//   - row: the row of the cell.
//
// Returns:
//   - bool: whether the cell is inside the zone.
func (z *Zone) Holds(col, row int) bool {
	return col >= z.Col && col < z.Col+z.Width && row >= z.Row && row < z.Row+z.Height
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

	c.zones = append(c.zones, Zone{Tag: tag, Col: left, Row: top, Width: right - left, Height: bottom - top})
}

// Zones returns the zones marked on the canvas, in the order they were marked.
//
// Returns:
//   - Zones: a copy of the zones.
func (c *Canvas) Zones() Zones {
	return slices.Clone(c.zones)
}
