// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package tui

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/internal/playback"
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

	assert.Equal(t, "1–13 of 1,046", rangeText(0, 13, 1046))
	assert.Equal(t, "1,040–1,046 of 1,046", rangeText(1039, 13, 1046), "the range stops at the last row")
	assert.Empty(t, rangeText(0, 13, 0), "an empty list has no range")

	for n, want := range map[int]string{0: "0", 999: "999", 1000: "1,000", 1234567: "1,234,567", -1284: "-1,284"} {
		assert.Equal(t, want, thousands(n))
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

			tbl := albumTable(&tt.area, designAlbums()[:1], &playback.State{}, &list{cursor: 0, offset: 0})
			require.Len(t, tbl.columns, 4)

			cols := []int{tbl.columns[0].col, tbl.columns[1].col, tbl.columns[2].col, tbl.columns[3].col}
			assert.Equal(t, []int{tt.album, tt.artist, tt.year, tt.length}, cols)
			assert.Equal(t, tt.albumWidth, tbl.columns[0].width)
			assert.Equal(t, tt.artistWidth, tbl.columns[1].width)
			assert.Equal(t, tt.area.col+tt.area.width-1, tbl.columns[3].col+tbl.columns[3].width,
				"the length ends one cell before the border")
		})
	}
}

// TestPlayingMarker covers the playing marker showing only on the album the current track
// plays from, never on the same album from another source.
func TestPlayingMarker(t *testing.T) {
	t.Parallel()

	st := designState()
	albums := designAlbums()[:2]
	albums[1] = albums[0]
	albums[1].Source = "navidrome:3"

	area := rect{col: 1, row: 3, width: 78, height: 15}
	tbl := albumTable(&area, albums, &st, &list{cursor: 0, offset: 0})

	assert.True(t, tbl.rows[0].playing, "the local Mezzanine plays")
	assert.False(t, tbl.rows[1].playing, "the Navidrome copy is not the one playing")
}

// TestAlbumsPanel covers the toolbar naming the listed source before the sort order, and the
// count and counter reading the source's total.
func TestAlbumsPanel(t *testing.T) {
	t.Parallel()

	spec := albumsPanel(2104, 94, 13, "Navidrome", gofiPalette(t))

	require.Len(t, spec.menus, 3)
	assert.Equal(t, "Navidrome ▾", spec.menus[0].text)
	assert.Equal(t, " · ", spec.menus[1].text)
	assert.Equal(t, "Recently added ▾", spec.menus[2].text)
	assert.Equal(t, "2,104", spec.count)
	assert.Equal(t, "95–107 of 2,104", spec.footer)
}
