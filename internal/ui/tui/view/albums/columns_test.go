// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package albums

import (
	"testing"
	"time"

	"github.com/stretchr/testify/assert"

	"github.com/nicholas-fedor/gofi/internal/ui/tui/designtest"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/layout"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/widget/table"
)

// day is a day, for the ages of the added times.
const day = 24 * time.Hour

// TestAddedText covers each unit of the added time on either side of where it starts, the
// years no board shows yet, a time past the clock's, and the zero times of an unknown added time
// and of a column that does not show. Every text fits the column.
func TestAddedText(t *testing.T) {
	t.Parallel()

	now := designtest.BoardNow()

	// tests lists how long ago an album was added with the text the column shows.
	tests := []struct {
		want string
		age  time.Duration
	}{
		{want: "just now", age: 0},
		{want: "just now", age: 59 * time.Minute},
		{want: "just now", age: -3 * time.Hour},
		{want: "1 h ago", age: time.Hour},
		{want: "23 h ago", age: 24*time.Hour - time.Second},
		{want: "yesterday", age: day},
		{want: "yesterday", age: 2*day - time.Second},
		{want: "2 d ago", age: 2 * day},
		{want: "6 d ago", age: 7*day - time.Second},
		{want: "1 wk ago", age: 7 * day},
		{want: "4 wk ago", age: 30 * day},
		{want: "1 mo ago", age: 31 * day},
		{want: "11 mo ago", age: 364 * day},
		{want: "1 yr ago", age: 365 * day},
		{want: "12 yr ago", age: 12*365*day + day},
	}

	for _, tt := range tests {
		t.Run(tt.age.String(), func(t *testing.T) {
			t.Parallel()

			got := addedText(now.Add(-tt.age), now)

			assert.Equal(t, tt.want, got)
			assert.LessOrEqual(t, len([]rune(got)), addedWidth)
		})
	}

	assert.Empty(t, addedText(time.Time{}, now), "an unknown added time")
	assert.Empty(t, addedText(now, time.Time{}), "no clock where the column does not show")
}

// TestColumnsOf covers the compact table matching the 80x24 board, the full layout's
// main panel matching the 120x36 board with the track count between the year and the length,
// and the 200x50 board's panel adding the genre after the artist and the added time after the
// length. A panel a cell narrower than that keeps the 120x36 columns, and a wider one gives the
// genre the room. The last column always ends one cell before the border.
func TestColumnsOf(t *testing.T) {
	t.Parallel()

	// tests lists the inside of the panel at each width, with the first column of each column
	// by title and the widths of the album, the artist and the genre.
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
