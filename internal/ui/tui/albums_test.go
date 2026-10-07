// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package tui

import (
	"testing"

	"github.com/stretchr/testify/assert"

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

	assert.Equal(t, "1–14 of 1,284", rangeText(0, 14, 1284))
	assert.Equal(t, "1,280–1,284 of 1,284", rangeText(1279, 14, 1284), "the range stops at the last row")
	assert.Empty(t, rangeText(0, 14, 0), "an empty list has no range")

	for n, want := range map[int]string{0: "0", 999: "999", 1000: "1,000", 1234567: "1,234,567", -1284: "-1,284"} {
		assert.Equal(t, want, thousands(n))
	}
}

// TestAlbumTableWide covers a wide window keeping the album and artist together at their
// capped widths while year, length and source stay at the right edge.
func TestAlbumTableWide(t *testing.T) {
	t.Parallel()

	area := rect{col: 1, row: 3, width: 164, height: 20}
	tbl := albumTable(&area, designAlbums()[:1], &playback.State{}, &list{cursor: 0, offset: 0})

	album, artist, year, length := tbl.columns[0], tbl.columns[1], tbl.columns[2], tbl.columns[3]
	assert.Equal(t, albumMaxWidth, album.width)
	assert.Equal(t, artistMaxWidth, artist.width)
	assert.Equal(t, album.col+album.width+margin, artist.col, "the artist follows the album")
	compact := rect{col: 1, row: 3, width: 78, height: 20}
	narrow := albumTable(&compact, designAlbums()[:1], &playback.State{}, &list{cursor: 0, offset: 0})
	assert.Equal(t, compact.col+compact.width-narrow.pillCol, area.col+area.width-tbl.pillCol,
		"the source pill keeps its distance from the right edge")
	assert.Greater(t, year.col, artist.col+artist.width+margin, "the extra width sits before the year")
	assert.Equal(t, year.col+yearWidth+lengthGap, length.col)
}
