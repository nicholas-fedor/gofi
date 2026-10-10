// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package tui

import (
	"testing"

	"github.com/stretchr/testify/assert"
)

// TestRadioLayoutShares covers the station and genre columns sharing what the columns at the
// right leave, by the 120x36 board's 29 to 23 split: the board's widths at 120 columns, and the
// station staying the wider at 80 and 200, where a fixed genre squeezed it or wasted the room.
func TestRadioLayoutShares(t *testing.T) {
	t.Parallel()

	// tests lists each panel inside with the widths of the station and genre columns.
	tests := []struct {
		// name names the case.
		name string
		// inside is the inside of the panel.
		inside rect
		// station and genre are the columns' widths.
		station, genre int
	}{
		{name: "120x36 board", inside: rect{col: 24, row: 2, width: 94, height: 30}, station: 29, genre: 23},
		{name: "80x24", inside: rect{col: 1, row: 3, width: 78, height: 14}, station: 21, genre: 15},
		{name: "200x50", inside: rect{col: 24, row: 2, width: 134, height: 44}, station: 52, genre: 40},
		{name: "too narrow", inside: rect{col: 1, row: 3, width: 30, height: 14}, station: 0, genre: 0},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			cols := radioLayout(&tt.inside)
			assert.Equal(t, tt.station, cols.station.width, "station")
			assert.Equal(t, tt.genre, cols.genre.width, "genre")
			assert.Equal(t, cols.codec.col-radioColumnGap, cols.genre.col+cols.genre.width,
				"the genre ends a gap before the codec")
		})
	}
}
