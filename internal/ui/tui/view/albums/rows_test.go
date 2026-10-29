// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package albums

import (
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/internal/media"
	"github.com/nicholas-fedor/gofi/internal/playback"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/canvas"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/designtest"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/layout"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/paging"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/widget/grid"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/widget/list"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/widget/table"
)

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
	failed := listOf(pagerOf(designtest.BoardAlbums(), designtest.AlbumsCount, 1))
	landAll(t, failed, failed.Load(t.Context(), testGen))
	failed.Point(paging.DefaultPageSize - 1)
	landAll(t, failed, failed.LoadAround(t.Context(), testGen, 1))

	ends := listOf(pagerOf(designtest.BoardAlbums(), designtest.AlbumsCount))
	landAll(t, ends, ends.Load(t.Context(), testGen))
	ends.Point(designtest.AlbumsCount - 1)
	landAll(t, ends, ends.LoadAround(t.Context(), testGen, 1))

	empty := listOf(pagerOf(nil, 0))
	landAll(t, empty, empty.Load(t.Context(), testGen))

	// tests lists a window and the first visible row, with the text each row should start with.
	tests := []struct {
		win   *list.List[media.Album]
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

			build := func(album *media.Album) table.Row { return albumRow(album, &playback.Item{}, time.Time{}) }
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

	album := designtest.BoardAlbums()[0]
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
			s.deps.Now = func() time.Time {
				reads++

				return designtest.BoardNow()
			}

			pal := designtest.Palette(t)
			cv := canvas.New(tt.width, tt.height, pal.Base)
			look := boardLook(pal, tt.width)
			st := designtest.State()

			Draw(cv, &layout.Rect{Col: 0, Row: 0, Width: tt.width, Height: tt.height}, &st, s, &look, pal)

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
	win := listOf(pagerOf(designtest.BoardAlbums()[:2], 2))
	landAll(t, win, win.Load(t.Context(), testGen))

	last := table.Row{Cells: []string{"+ New playlist"}, Note: nil, Playing: false, Pending: true, Favorite: false, Failed: false}
	build := func(album *media.Album) table.Row { return albumRow(album, &playback.Item{}, time.Time{}) }
	ends := grid.Ends{Last: &last, Loading: "", Empty: emptyCopy}

	rows := grid.Rows(win, 0, 5, build, &ends, pal)
	require.Len(t, rows, 3)
	assert.Equal(t, last, rows[2])

	assert.Len(t, grid.Rows(win, 1, 1, build, &ends, pal), 1, "the row after the last does not show")
}
