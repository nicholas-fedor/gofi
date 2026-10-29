// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package radio

import (
	"testing"

	"github.com/stretchr/testify/assert"

	"github.com/nicholas-fedor/gofi/internal/ui/tui/layout"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/widget/table"
)

// TestRadioLayoutShares covers the station and genre columns sharing what the columns at the
// right leave, by the 120x36 board's 29 to 23 split. At 120 columns they take the board's
// widths. At 80 and 200 the station stays the wider, where a fixed genre would squeeze it or
// waste the room.
func TestRadioLayoutShares(t *testing.T) {
	t.Parallel()

	// tests lists each panel inside with the widths of the station and genre columns.
	tests := []struct {
		// name names the case.
		name string
		// inside is the inside of the panel.
		inside layout.Rect
		// station and genre are the columns' widths.
		station, genre int
	}{
		{name: "120x36 board", inside: layout.Rect{Col: 24, Row: 2, Width: 94, Height: 30}, station: 29, genre: 23},
		{name: "80x24", inside: layout.Rect{Col: 1, Row: 3, Width: 78, Height: 14}, station: 21, genre: 15},
		{name: "200x50", inside: layout.Rect{Col: 24, Row: 2, Width: 134, Height: 44}, station: 52, genre: 40},
		{name: "too narrow", inside: layout.Rect{Col: 1, Row: 3, Width: 30, Height: 14}, station: 0, genre: 0},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			cols := layoutColumns(&tt.inside)
			assert.Equal(t, tt.station, cols.station.Width, "station")
			assert.Equal(t, tt.genre, cols.genre.Width, "genre")
			assert.Equal(t, cols.codec.Col-table.StationGap, cols.genre.Col+cols.genre.Width,
				"the genre ends a gap before the codec")
		})
	}
}
