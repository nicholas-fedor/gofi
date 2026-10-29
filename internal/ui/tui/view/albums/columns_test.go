// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package albums

import (
	"testing"
	"time"

	"github.com/stretchr/testify/assert"

	"github.com/nicholas-fedor/gofi/internal/ui/format"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/designtest"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/layout"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/widget/table"
)

// TestAddedFits covers the added time column holding the longest texts [format.AddedAgo] gives,
// yesterday and 11 mo ago, as the 200x50 board shows them.
func TestAddedFits(t *testing.T) {
	t.Parallel()

	now := designtest.BoardNow()

	for _, age := range []time.Duration{24 * time.Hour, 364 * 24 * time.Hour, 12*365*24*time.Hour + 24*time.Hour} {
		assert.LessOrEqual(t, len([]rune(format.AddedAgo(now.Add(-age), now))), addedWidth, "%s", age)
	}
}

// TestColumnsOf covers the table's columns at each board's width:
//   - the compact table matches the 80x24 board.
//   - the full layout's main panel matches the 120x36 board, with the track count between the
//     year and the length.
//   - the 200x50 board's panel adds the genre after the artist and the added time after the
//     length.
//
// A panel a cell narrower than that keeps the 120x36 columns, and a wider one gives the genre the
// room. The last column always ends one cell before the border.
func TestColumnsOf(t *testing.T) {
	t.Parallel()

	// tests lists the inside of the panel at each width. Each case has the first column of each
	// column by title and the widths of the album, the artist and the genre.
	tests := []struct {
		cols                    map[string]int
		name                    string
		area                    layout.Rect
		albumWidth, artistWidth int
		genreWidth              int
	}{
		{
			name: "80 columns", area: layout.Rect{Col: 1, Row: 3, Width: 78, Height: 15},
			cols:       map[string]int{"Album": 3, "Artist": 36, "Year": 66, "Length": 72},
			albumWidth: 31, artistWidth: 28,
		},
		{
			name: "120 columns beside the sidebar", area: layout.Rect{Col: 25, Row: 2, Width: 94, Height: 27},
			cols:       map[string]int{"Album": 27, "Artist": 67, "Year": 101, "Trk": 107, "Length": 112},
			albumWidth: table.AlbumMaxWidth, artistWidth: table.ArtistMaxWidth,
		},
		{
			name: "a cell short of the genre", area: layout.Rect{Col: 25, Row: 2, Width: 133, Height: 41},
			cols:       map[string]int{"Album": 27, "Artist": 67, "Year": 140, "Trk": 146, "Length": 151},
			albumWidth: table.AlbumMaxWidth, artistWidth: table.ArtistMaxWidth,
		},
		{
			name: "200 columns beside the Up next panel", area: layout.Rect{Col: 25, Row: 2, Width: 134, Height: 41},
			cols: map[string]int{
				"Album": 27, "Artist": 71, "Genre": 107, "Year": 130, "Trk": 136, "Length": 141, "Added": 149,
			},
			albumWidth: genreAlbumWidth, artistWidth: genreArtistWidth, genreWidth: genreMinWidth,
		},
		{
			name: "179 columns without the Up next panel", area: layout.Rect{Col: 25, Row: 2, Width: 153, Height: 31},
			cols: map[string]int{
				"Album": 27, "Artist": 71, "Genre": 107, "Year": 149, "Trk": 155, "Length": 160, "Added": 168,
			},
			albumWidth: genreAlbumWidth, artistWidth: genreArtistWidth, genreWidth: 40,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			cols, widths, last := map[string]int{}, map[string]int{}, 0
			for _, col := range columnsOf(&tt.area) {
				cols[col.Title], widths[col.Title] = col.Col, col.Width
				last = max(last, col.Col+col.Width)
			}

			assert.Equal(t, tt.cols, cols)
			assert.Equal(t, tt.albumWidth, widths["Album"])
			assert.Equal(t, tt.artistWidth, widths["Artist"])
			assert.Equal(t, tt.genreWidth, widths["Genre"])
			assert.Equal(t, tt.area.Col+tt.area.Width-1, last, "the last column ends one cell before the border")
		})
	}
}
