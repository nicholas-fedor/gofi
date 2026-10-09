// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package tui

import (
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/internal/playback"
	"github.com/nicholas-fedor/gofi/internal/sources"
)

// TestAlbumText covers the year, length, range and thousands formatting of the Albums panel,
// including the empty and edge cases the design boards do not show.
func TestAlbumText(t *testing.T) {
	t.Parallel()

	assert.Equal(t, "1998", yearText(1998))
	assert.Empty(t, yearText(0), "an unknown year shows nothing")
	assert.Empty(t, yearText(1), "a broken tag shows nothing")

	assert.Equal(t, "63:23", albumLength(mmss(63, 23)))
	assert.Equal(t, "0:05", albumLength(mmss(0, 5)))

	assert.Equal(t, "1–13 of 1,046", rangeText(0, 13, 1046, "1,046"))
	assert.Equal(t, "1,040–1,046 of 1,046", rangeText(1039, 13, 1046, "1,046"), "the range stops at the last row")
	assert.Equal(t, "489–500 of 500+", rangeText(488, 13, 500, "500+"), "rows not loaded yet are left out")
	assert.Empty(t, rangeText(0, 13, 0, ""), "an empty list has no range")

	for n, want := range map[int]string{0: "0", 999: "999", 1000: "1,000", 1234567: "1,234,567", -1284: "-1,284"} {
		assert.Equal(t, want, thousands(n))
	}
}

// TestCountText covers the count of a listing: empty while nothing has loaded, the total once
// it is known, and the rows loaded so far with a plus while more may follow.
func TestCountText(t *testing.T) {
	t.Parallel()

	// tests lists a window with the count it should show.
	tests := []struct {
		win  *window[int]
		name string
		want string
	}{
		{name: "nothing loaded", win: newWindow[int](defaultPageSize), want: ""},
		{name: "known total", win: loadedWindow(1046, 1046, 0), want: "1,046"},
		{name: "unknown total", win: loadedWindow(800, sources.TotalUnknown, 0, 1, 2, 3, 4), want: "500+"},
		{name: "empty listing", win: loadedWindow(0, 0, 0), want: "0"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			assert.Equal(t, tt.want, countText(tt.win))
		})
	}
}

// TestAlbumTableColumns covers the compact table matching the 80x24 board, and a wide window
// keeping the album and artist together at their capped widths while the year and length stay
// at the right edge.
func TestAlbumTableColumns(t *testing.T) {
	t.Parallel()

	// tests lists the inside of the panel at each width, with the columns it should get.
	tests := []struct {
		name                        string
		area                        rect
		album, artist, year, length int
		albumWidth, artistWidth     int
	}{
		{
			name: "80 columns", area: rect{col: 1, row: 3, width: 78, height: 15},
			album: 3, artist: 36, year: 66, length: 72, albumWidth: 31, artistWidth: 28,
		},
		{
			name: "200 columns", area: rect{col: 1, row: 3, width: 198, height: 20},
			album: 3, artist: 43, year: 186, length: 192, albumWidth: albumMaxWidth, artistWidth: artistMaxWidth,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			vw := designView(t, "compact-albums-80x24.txt")
			tbl := albumTable(&tt.area, &vw, &playback.State{}, &list{cursor: 0, offset: 0}, gofiPalette(t))
			require.Len(t, tbl.columns, 4)

			cols := []int{tbl.columns[0].col, tbl.columns[1].col, tbl.columns[2].col, tbl.columns[3].col}
			assert.Equal(t, []int{tt.album, tt.artist, tt.year, tt.length}, cols)
			assert.Equal(t, tt.albumWidth, tbl.columns[0].width)
			assert.Equal(t, tt.artistWidth, tbl.columns[1].width)
			assert.Equal(t, tt.area.col+tt.area.width-1, tbl.columns[3].col+tbl.columns[3].width,
				"the length ends one cell before the border")
			assert.Len(t, tbl.rows, tt.area.height-headerRows, "only the visible rows are built")
		})
	}
}

// TestAlbumRows covers the rows that hold no album: dim ellipses for rows still loading, one
// loading row while nothing has loaded, one error row where loading stopped with blank rows
// after it, and no rows past the end of the listing.
func TestAlbumRows(t *testing.T) {
	t.Parallel()

	pal := gofiPalette(t)
	failed := newWindow[sources.Album](defaultPageSize)
	deliver(failed, 0, listingPage(designAlbums(), 0, designAlbumCount))
	failPage(failed, 1)

	ends := newWindow[sources.Album](defaultPageSize)
	deliver(ends, 10, listingPage(designAlbums(), 10, designAlbumCount))

	// tests lists a window and the first visible row, with the text each row should start with.
	tests := []struct {
		win   *window[sources.Album]
		name  string
		want  []string
		first int
	}{
		{
			name: "loading", win: newWindow[sources.Album](defaultPageSize), first: 0,
			want: []string{"◐ loading albums from Local…"},
		},
		{
			name: "pending rows", win: designView(t, "compact-albums-80x24.txt").albums, first: 97,
			want: []string{"Album", "Album", "Album", "…", "…"},
		},
		{
			name: "failed page", win: failed, first: 97,
			want: []string{"Album", "Album", "Album", "× load failed · ctrl+r"},
		},
		{
			name: "end of the listing", win: ends, first: 1043,
			want: []string{"Album", "Album", "Album"},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			vw := view{albums: tt.win, source: localName, albumList: list{cursor: 0, offset: 0}, tab: tabAlbums, cursor: 0}
			rows := albumRows(&vw, tt.first, 5, &playback.Item{}, pal)

			got := make([]string, 0, len(rows))
			for i := range rows {
				got = append(got, rowText(&rows[i]))
			}

			assert.Equal(t, tt.want, got)
		})
	}
}

// rowText returns the text a table row starts with: its first cell, or its note.
//
// Parameters:
//   - row: the row.
//
// Returns:
//   - string: the text.
func rowText(row *tableRow) string {
	var text strings.Builder

	if len(row.cells) > 0 {
		text.WriteString(row.cells[0])
	}

	for _, seg := range row.note {
		text.WriteString(seg.text)
	}

	return text.String()
}

// TestPlayingMarker covers the playing marker showing only on the album the current track
// plays from, never on the same album from another source.
func TestPlayingMarker(t *testing.T) {
	t.Parallel()

	st := designState()
	playing, _ := current(&st)

	album := designAlbums()[0]
	copied := album
	copied.Source = "navidrome:3"

	assert.True(t, albumRow(&album, &playing).playing, "the local Mezzanine plays")
	assert.False(t, albumRow(&copied, &playing).playing, "the Navidrome copy is not the one playing")
}

// TestAlbumsPanel covers the toolbar naming the listed source before the sort order, the count
// and counter reading the source's total, and the count keeping its cells for the toolbar.
func TestAlbumsPanel(t *testing.T) {
	t.Parallel()

	vw := designView(t, "albums-80x24-rows-loading.txt")
	spec := albumsPanel(&vw, 94, 13, gofiPalette(t))

	require.Len(t, spec.menus, 3)
	assert.Equal(t, "Navidrome ▾", spec.menus[0].text)
	assert.Equal(t, " · ", spec.menus[1].text)
	assert.Equal(t, "Recently added ▾", spec.menus[2].text)
	assert.Equal(t, "2,104", spec.count)
	assert.Equal(t, "95–107 of 2,104", spec.footer)
	assert.Equal(t, albumCountCells, spec.countCells)
}
