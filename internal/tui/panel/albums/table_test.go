// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package albums

import (
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/internal/catalog"
	"github.com/nicholas-fedor/gofi/internal/format"
	"github.com/nicholas-fedor/gofi/internal/playback/queue"
	"github.com/nicholas-fedor/gofi/internal/tui/components/grid"
	"github.com/nicholas-fedor/gofi/internal/tui/components/list"
	"github.com/nicholas-fedor/gofi/internal/tui/components/paging"
	"github.com/nicholas-fedor/gofi/internal/tui/components/table"
	"github.com/nicholas-fedor/gofi/internal/tui/designtest"
	"github.com/nicholas-fedor/gofi/internal/tui/designtest/library"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/layout"
)

// TestAddedFits covers the added time column holding the longest texts [format.AddedAgo] gives,
// yesterday and 11 mo ago, as the 200x50 board shows them.
func TestAddedFits(t *testing.T) {
	t.Parallel()

	now := library.BoardNow()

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

// TestAlbumText covers the track count text of the Albums panel, including the unknown count the
// design boards do not show.
func TestAlbumText(t *testing.T) {
	t.Parallel()

	assert.Equal(t, "11", tracksText(11))
	assert.Empty(t, tracksText(0), "an unknown track count shows nothing")
}

// TestAlbumRows covers the rows that hold no album:
//   - dim ellipses for rows still loading.
//   - one loading row while nothing has loaded.
//   - one error row where loading stopped, with blank rows after it.
//   - no rows past the end of the listing.
func TestAlbumRows(t *testing.T) {
	t.Parallel()

	pal := designtest.Palette(t)
	failed := listOf(pagerOf(library.BoardAlbums(), library.AlbumsCount, 1))
	landAll(t, failed, failed.Load(t.Context(), testGen))
	failed.Point(paging.DefaultPageSize - 1)
	landAll(t, failed, failed.LoadAround(t.Context(), testGen, 1))

	ends := listOf(pagerOf(library.BoardAlbums(), library.AlbumsCount))
	landAll(t, ends, ends.Load(t.Context(), testGen))
	ends.Point(library.AlbumsCount - 1)
	landAll(t, ends, ends.LoadAround(t.Context(), testGen, 1))

	empty := listOf(pagerOf(nil, 0))
	landAll(t, empty, empty.Load(t.Context(), testGen))

	// tests lists a window and the first visible row, with the text each row should start with.
	tests := []struct {
		win   *list.List[catalog.Album]
		name  string
		want  []string
		first int
	}{
		{
			name: "loading", win: listOf(pagerOf(nil, 0)), first: 0,
			want: []string{"◐ loading albums from Local…"},
		},
		{
			name: "pending rows", win: boardList(t), first: 97,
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
		{name: "no albums", win: empty, first: 0, want: []string{emptyCopy}},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			build := func(album *catalog.Album) table.Row { return albumRow(album, &queue.Item{}, time.Time{}) }
			ends := grid.Ends{Last: nil, Loading: loadingCopy + "Local", Empty: emptyCopy}
			rows := grid.Rows(tt.win, tt.first, 5, build, &ends, pal)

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

	st := designtest.State()
	playing, _ := st.NowPlaying()

	album := library.BoardAlbums()[0]
	copied := album
	copied.Source = "subsonic:3"

	assert.True(t, albumRow(&album, &playing, time.Time{}).Playing, "the local Mezzanine plays")
	assert.False(t, albumRow(&copied, &playing, time.Time{}).Playing, "the Navidrome copy is not the one playing")
}

// TestListClock covers the list reading the clock once, for the added times of every row. It
// reads it only where the added time column shows, so narrower panels never read it.
func TestListClock(t *testing.T) {
	t.Parallel()

	// tests lists a panel with how many times the list reads the clock.
	tests := []struct {
		name          string
		width, height int
		reads         int
	}{
		{name: "120x36", width: fullWidth, height: fullHeight, reads: 0},
		{name: "200x50", width: 136, height: 43, reads: 1},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			reads := 0
			s, _ := boardState(t)
			s.rt.Now = func() time.Time {
				reads++

				return library.BoardNow()
			}

			cv := listCanvas(t, s, tt.width, tt.height)

			assert.Equal(t, tt.reads, reads)

			if tt.reads > 0 {
				assert.Contains(t, strings.Split(cv.Plain(), "\n")[3], "Trip hop")
				assert.Contains(t, strings.Split(cv.Plain(), "\n")[3], "2 h ago")
			}
		})
	}
}

// TestRowsEnd covers the row after a listing's last row, which shows once the listing has ended
// and the row after its last shows.
func TestRowsEnd(t *testing.T) {
	t.Parallel()

	pal := designtest.Palette(t)
	win := listOf(pagerOf(library.BoardAlbums()[:2], 2))
	landAll(t, win, win.Load(t.Context(), testGen))

	last := table.Row{Cells: []string{"+ New playlist"}, Note: nil, Playing: false, Pending: true, Favorite: false, Failed: false}
	build := func(album *catalog.Album) table.Row { return albumRow(album, &queue.Item{}, time.Time{}) }
	ends := grid.Ends{Last: &last, Loading: "", Empty: emptyCopy}

	rows := grid.Rows(win, 0, 5, build, &ends, pal)
	require.Len(t, rows, 3)
	assert.Equal(t, last, rows[2])

	assert.Len(t, grid.Rows(win, 1, 1, build, &ends, pal), 1, "the row after the last does not show")
}
