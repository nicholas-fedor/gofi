// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package nowplaying

import (
	"github.com/nicholas-fedor/gofi/internal/ui/tui/canvas"
)

// Zones are the zones of the parts of the Now playing view whose clicks the caller acts on.
type Zones struct {
	// UpNext returns the zone of an entry of the up next list by its ID in the queue. A
	// double-click plays the entry.
	UpNext func(id uint64) any
}

// markUpNext marks a row of the up next list from col to end with the entry's zone.
//
// Parameters:
//   - cv: the canvas to mark.
//   - col: the first column of the row.
//   - end: the column just right of the row.
//   - row: the canvas row.
//   - id: the entry's ID in the queue.
//   - zones: the zones the caller acts on.
func markUpNext(cv *canvas.Canvas, col, end, row int, id uint64, zones *Zones) {
	if end > col {
		cv.Mark(col, row, end-col, 1, zones.UpNext(id))
	}
}
