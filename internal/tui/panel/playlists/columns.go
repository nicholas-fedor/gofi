// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package playlists

import (
	"github.com/nicholas-fedor/gofi/internal/catalog"
	"github.com/nicholas-fedor/gofi/internal/tui/components/menu"
	"github.com/nicholas-fedor/gofi/internal/tui/components/table"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/canvas"
)

// columnZone is the title of a column of the playlists table whose order the listed source offers.
// A click lists in that order, or runs it the other way when it is in use.
type columnZone struct {
	// Order is the order a click on the column lists in.
	Order catalog.PlaylistSort
}

// arrowed returns the playlists table's columns with an arrow on the title of the column the
// listing is ordered by, which is the playlist's name from A to Z, or its count, the most first.
//
// Parameters:
//   - columns: the table's columns, in the order of a row's cells.
//
// Returns:
//   - []table.Column: the columns, in a new slice.
func (s *State) arrowed(columns []table.Column) []table.Column {
	inUse, at := s.order.InUse(), -1

	for i := range columns {
		if named, ok := columnOrder(i); ok && named == inUse {
			at = i
		}
	}

	// The count lists the most first, and the name the lowest value first.
	return table.Arrowed(columns, at, (inUse == catalog.PlaylistTracks) != s.order.Reversed())
}

// markColumns marks the titles of the playlists table's columns whose order the listed source
// offers. A click on a marked title lists in its order.
//
// Parameters:
//   - cv: the canvas to mark.
//   - row: the row of the table's header.
//   - columns: the table's columns, in the order of a row's cells.
//   - listed: the order of the listing, with the orders the source offers.
func markColumns(cv *canvas.Canvas, row int, columns []table.Column, listed *menu.Order[catalog.PlaylistSort]) {
	for i, col := range columns {
		named, ok := columnOrder(i)
		if !ok || !listed.Offers(named) {
			continue
		}

		cv.MarkHover(col.Col, row, col.Width, 1, columnZone{Order: named})
	}
}

// columnOrder returns the order a playlists table column lists in.
//
// Parameters:
//   - column: the column's place in a row's cells.
//
// Returns:
//   - catalog.PlaylistSort: the order.
//   - bool: whether the column has an order.
func columnOrder(column int) (catalog.PlaylistSort, bool) {
	switch column {
	case cellName:
		return catalog.PlaylistName, true
	case cellCount:
		return catalog.PlaylistTracks, true
	default:
		return 0, false
	}
}
