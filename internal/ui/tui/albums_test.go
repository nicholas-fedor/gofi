// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package tui

import (
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/internal/playback"
	"github.com/nicholas-fedor/gofi/internal/sources"
	"github.com/nicholas-fedor/gofi/internal/ui/theme"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/canvas"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/layout"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/paging"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/widget/table"
)

// TestAlbumText covers the year, track count, length and range text of the Albums panel,
// including the empty and edge cases the design boards do not show.
func TestAlbumText(t *testing.T) {
	t.Parallel()

	assert.Equal(t, "1998", yearText(1998))
	assert.Empty(t, yearText(0), "an unknown year shows nothing")
	assert.Empty(t, yearText(1), "a broken tag shows nothing")

	assert.Equal(t, "11", tracksText(11))
	assert.Empty(t, tracksText(0), "an unknown track count shows nothing")

	assert.Equal(t, "63:23", albumLength(mmss(63, 23)))
	assert.Equal(t, "0:05", albumLength(mmss(0, 5)))

	assert.Equal(t, "1–13 of 1,046", rangeText(0, 13, 1046, "1,046"))
	assert.Equal(t, "1,040–1,046 of 1,046", rangeText(1039, 13, 1046, "1,046"), "the range stops at the last row")
	assert.Equal(t, "489–500 of 500+", rangeText(488, 13, 500, "500+"), "rows not loaded yet are left out")
	assert.Empty(t, rangeText(0, 13, 0, ""), "an empty list has no range")
}

// TestCountText covers the count of a listing: empty while nothing has loaded, the total once
// it is known, and the rows loaded so far with a plus while more may follow.
func TestCountText(t *testing.T) {
	t.Parallel()

	// tests lists a window with the count it should show.
	tests := []struct {
		win  *paging.Window[int]
		name string
		want string
	}{
		{name: "nothing loaded", win: paging.NewWindow[int](paging.DefaultPageSize), want: ""},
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

// TestAlbumTableColumns covers the compact table matching the 80x24 board, the full layout's
// main panel matching the 120x36 board with the track count between the year and the length,
// and the 200x50 board's panel adding the genre after the artist and the added time after the
// length. A panel a cell narrower than that keeps the 120x36 columns, and a wider one gives the
// genre the room. The last column always ends one cell before the border.
func TestAlbumTableColumns(t *testing.T) {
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

			vw := designView(t, "compact-albums-80x24.txt")
			tbl := albumTable(&tt.area, &vw, &vw.shelf, &playback.State{}, &paging.Position{Cursor: 0, Offset: 0}, gofiPalette(t))

			cols, widths, last := map[string]int{}, map[string]int{}, 0
			for _, col := range tbl.Columns {
				cols[col.Title], widths[col.Title] = col.Col, col.Width
				last = max(last, col.Col+col.Width)
			}

			assert.Equal(t, tt.cols, cols)
			assert.Equal(t, tt.albumWidth, widths["Album"])
			assert.Equal(t, tt.artistWidth, widths["Artist"])
			assert.Equal(t, tt.genreWidth, widths["Genre"])
			assert.Equal(t, tt.area.Col+tt.area.Width-1, last, "the last column ends one cell before the border")
			assert.Len(t, tbl.Rows, tt.area.Height-table.HeaderRows, "only the visible rows are built")
		})
	}
}

// TestAlbumRows covers the rows that hold no album: dim ellipses for rows still loading, one
// loading row while nothing has loaded, one error row where loading stopped with blank rows
// after it, and no rows past the end of the listing.
func TestAlbumRows(t *testing.T) {
	t.Parallel()

	pal := gofiPalette(t)
	failed := paging.NewWindow[sources.Album](paging.DefaultPageSize)
	deliver(failed, 0, listingPage(designAlbums(), 0, designAlbumCount))
	failPage(failed, 1)

	ends := paging.NewWindow[sources.Album](paging.DefaultPageSize)
	deliver(ends, 10, listingPage(designAlbums(), 10, designAlbumCount))

	empty := paging.NewWindow[sources.Album](paging.DefaultPageSize)
	deliver(empty, 0, sources.Page[sources.Album]{Items: nil, Total: 0})

	// tests lists a window and the first visible row, with the text each row should start with.
	tests := []struct {
		win   *paging.Window[sources.Album]
		name  string
		want  []string
		first int
	}{
		{
			name: "loading", win: paging.NewWindow[sources.Album](paging.DefaultPageSize), first: 0,
			want: []string{"◐ loading albums from Local…"},
		},
		{
			name: "pending rows", win: designView(t, "compact-albums-80x24.txt").shelf.albums, first: 97,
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
		{name: "no albums", win: empty, first: 0, want: []string{noAlbumsCopy}},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			sh := shelf{albums: tt.win, source: localName, albumList: paging.Position{Cursor: 0, Offset: 0}}
			rows := albumRows(&sh, tt.first, 5, cardBuilder(&sh, &playback.Item{}), pal)

			got := make([]string, 0, len(rows))
			for i := range rows {
				got = append(got, rowText(&rows[i]))
			}

			assert.Equal(t, tt.want, got)
		})
	}
}

// TestNoAlbumsRow covers a source whose listing holds no albums: the list and the grid show one
// row in text-dim that says so, in place of a blank table.
func TestNoAlbumsRow(t *testing.T) {
	t.Parallel()

	m, _ := tabsModel(t, 120, 36, listingBrowser("local", 0, 0))
	frame := render(m.width, m.height, &m.state, &m.view, &m.palette)
	rows := strings.Split(frame.Plain(), "\n")

	at := strings.Index(rows[4], noAlbumsCopy)
	require.GreaterOrEqual(t, at, 0, rows[4])
	assert.Equal(t, m.palette.Style(theme.TextDim, theme.Background, false),
		frame.StyleAt(canvas.Width(rows[4][:at]), 4), "the row is dim")

	pressAndLoad(t, m, keyRune('v'))
	assert.Contains(t, plainFrame(m), noAlbumsCopy, "the grid says so too")
}

// rowText returns the text a table row starts with: its first cell, or its note.
//
// Parameters:
//   - row: the row.
//
// Returns:
//   - string: the text.
func rowText(row *table.Row) string {
	var text strings.Builder

	if len(row.Cells) > 0 {
		text.WriteString(row.Cells[0])
	}

	for _, seg := range row.Note {
		text.WriteString(seg.Text)
	}

	return text.String()
}

// TestPlayingMarker covers the playing marker showing only on the album the current track
// plays from, never on the same album from another source.
func TestPlayingMarker(t *testing.T) {
	t.Parallel()

	st := designState()
	playing, _ := st.NowPlaying()

	album := designAlbums()[0]
	copied := album
	copied.Source = "navidrome:3"

	assert.True(t, albumRow(&album, &playing, time.Time{}).Playing, "the local Mezzanine plays")
	assert.False(t, albumRow(&copied, &playing, time.Time{}).Playing, "the Navidrome copy is not the one playing")
}

// TestAlbumTableClock covers the table reading the clock once, for the added times of every row,
// and only where the added time column shows, so narrower panels never read it.
func TestAlbumTableClock(t *testing.T) {
	t.Parallel()

	// tests lists the inside of a panel with how many times the table reads the clock.
	tests := []struct {
		name  string
		area  layout.Rect
		reads int
	}{
		{name: "120x36", area: layout.Rect{Col: 25, Row: 2, Width: 94, Height: 27}, reads: 0},
		{name: "200x50", area: layout.Rect{Col: 25, Row: 2, Width: 134, Height: 41}, reads: 1},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			reads := 0
			vw := designView(t, "albums-200x50-playing.txt")
			vw.now = func() time.Time {
				reads++

				return designNow()
			}

			tbl := albumTable(&tt.area, &vw, &vw.shelf, &playback.State{}, &paging.Position{Cursor: 0, Offset: 0}, gofiPalette(t))

			assert.Equal(t, tt.reads, reads)

			if tt.reads > 0 {
				assert.Equal(t, "2 h ago", tbl.Rows[0].Cells[cellAdded])
				assert.Equal(t, "Trip hop", tbl.Rows[0].Cells[cellAdded-1])
			}
		})
	}
}
