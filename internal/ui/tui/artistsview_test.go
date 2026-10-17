// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package tui

import (
	"fmt"
	"strings"
	"testing"
	"time"

	"github.com/charmbracelet/x/ansi"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/internal/playback"
	"github.com/nicholas-fedor/gofi/internal/sources"
	"github.com/nicholas-fedor/gofi/internal/ui/theme"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/canvas"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/layout"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/paging"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/style"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/widget/table"
)

// artistsPlaying returns the playback state of the Artists board: Dissolved Girl playing from
// the local files.
func artistsPlaying() playback.State {
	item := artistsMezzanineTracks()[5].Item()

	return playback.State{
		Queue:    []playback.Entry{{ID: 1, Item: item}},
		Current:  1,
		Position: mmss(2, 7),
		Duration: item.Duration,
		Volume:   0.72,
		Status:   playback.StatusPlaying,
		Repeat:   playback.RepeatAll,
	}
}

// artistsBoardPlayback returns the playback state of the full Artists board: the full layout
// boards' state, with the current entry, Dissolved Girl, being the sixth track of the board's
// Mezzanine, so the Tracks column marks it.
func artistsBoardPlayback() playback.State {
	st := historyState()
	st.Queue[st.Index()].Item.Ref = artistsMezzanineTracks()[5].Ref

	return st
}

// artistsCanvas draws the Artists panel at the size of the full layout's main panel at 120x36,
// at the canvas origin.
//
// Parameters:
//   - t: the test.
//   - s: the view.
//   - st: the playback state.
//
// Returns:
//   - *canvas.Canvas: the canvas, the size of the panel.
func artistsCanvas(t *testing.T, s *artistsState, st *playback.State) *canvas.Canvas {
	t.Helper()

	return artistsCanvasWith(t, s, st, &favoriteMarks{})
}

// artistsCanvasWith draws the Artists panel alone, as artistsCanvas does, with the favorites
// marks marks.
func artistsCanvasWith(t *testing.T, s *artistsState, st *playback.State, marks *favoriteMarks) *canvas.Canvas {
	t.Helper()

	pal := gofiPalette(t)
	area := layout.Rect{Col: 0, Row: 0, Width: layout.FullMinWidth - sidebarWidth, Height: panelHeight(36)}
	cv := canvas.New(area.Width, area.Height, pal.Base)

	drawArtists(cv, &area, st, s, &sourceMenu{}, marks, pal)

	return cv
}

// artistsStyleAtCol returns the escape sequence in effect at a column of a rendered row.
//
// Parameters:
//   - t: the test.
//   - row: a row of [canvas.Canvas.Render].
//   - col: the column.
//
// Returns:
//   - string: the last escape sequence before the cell at col.
func artistsStyleAtCol(t *testing.T, row string, col int) string {
	t.Helper()

	paint, at := "", 0

	for row != "" {
		if strings.HasPrefix(row, "\x1b[") {
			end := strings.IndexByte(row, 'm') + 1
			paint, row = row[:end], row[end:]

			continue
		}

		cluster, width := ansi.FirstGraphemeCluster(row, ansi.GraphemeWidth)
		if at == col {
			return paint
		}

		at += width
		row = row[len(cluster):]
	}

	require.Failf(t, "column past the row", "column %d", col)

	return ""
}

// TestDrawArtistsMatchesBoard covers the Artists panel reproducing the main panel of the Artists
// board cell for cell: Massive Attack under the artist cursor, its albums with Mezzanine in
// focus, and the tracks of Mezzanine with Dissolved Girl playing.
func TestDrawArtistsMatchesBoard(t *testing.T) {
	t.Parallel()

	area := layout.Rect{Col: sidebarWidth, Row: fullTop, Width: layout.FullMinWidth - sidebarWidth, Height: panelHeight(36)}
	want := frameRegion(t, "artists-120x36.txt", &area)
	s, _, _ := artistsBoardState(t)
	st := artistsPlaying()
	rows := strings.Split(artistsCanvas(t, s, &st).Plain(), "\n")

	require.Len(t, rows, len(want))

	for i, row := range rows {
		assert.Equal(t, want[i], row, "board row %d", fullTop+i)
	}
}

// TestDrawArtistsStyles covers the colors of the columns: the column in focus with the accent
// header and rule and the selection on its cursor row, the column left of it with its cursor
// row on the alternate surface, and the playing track in the playing color, as the board shows
// them. Years and lengths are muted and the playing title bold, as the Albums, Tracks, Queue and
// album detail boards show them, where the Artists board draws them dim and regular.
func TestDrawArtistsStyles(t *testing.T) {
	t.Parallel()

	pal := gofiPalette(t)
	s, _, _ := artistsBoardState(t)
	st := artistsPlaying()
	rows := strings.Split(artistsCanvas(t, s, &st).Render(), "\n")

	// tests lists a row, the text on it and the style the text takes.
	tests := []struct {
		name  string
		text  string
		style canvas.Style
		row   int
	}{
		{name: "Artists header", row: 1, text: "Artists", style: pal.Style(theme.TextMuted, theme.Background, true)},
		{name: "artist count", row: 1, text: "336", style: pal.Style(theme.TextDim, theme.Background, false)},
		{name: "Albums header", row: 1, text: "Albums", style: pal.Style(theme.Accent, theme.Background, true)},
		{name: "Tracks header", row: 1, text: "Tracks", style: pal.Style(theme.TextMuted, theme.Background, true)},
		{name: "artist", row: 3, text: "Air", style: pal.Style(theme.Text, theme.Background, false)},
		{name: "year", row: 3, text: "1991", style: pal.Style(theme.TextMuted, theme.Background, false)},
		{name: "length", row: 3, text: "6:18", style: pal.Style(theme.TextMuted, theme.Background, false)},
		{name: "trail", row: 17, text: "Massive", style: pal.Style(theme.Text, theme.SurfaceAlt, true)},
		{name: "selection", row: 5, text: "Mezzanine", style: pal.Style(theme.SelectionFg, theme.SelectionBg, true)},
		{name: "selected year", row: 5, text: "1998", style: pal.Style(theme.SelectionFg, theme.SelectionBg, false)},
		{name: "marker", row: 8, text: style.GlyphPlaying, style: pal.Style(theme.Playing, theme.Background, false)},
		{name: "playing", row: 8, text: "Dissolved", style: pal.Style(theme.Playing, theme.Background, true)},
		{name: "playing length", row: 8, text: "6:05", style: pal.Style(theme.TextMuted, theme.Background, false)},
	}

	for _, tt := range tests {
		assert.Equal(t, styleCode(t, tt.style), styleAt(t, rows[tt.row], tt.text), tt.name)
	}

	// cells lists cells the text search cannot reach: the rules, the dividers and the fills.
	cells := []struct {
		name     string
		style    canvas.Style
		row, col int
	}{
		{name: "artist rule", row: 2, col: 10, style: pal.Style(theme.Border, theme.Background, false)},
		{name: "album rule", row: 2, col: 40, style: pal.Style(theme.Accent, theme.Background, false)},
		{name: "track rule", row: 2, col: 80, style: pal.Style(theme.Border, theme.Background, false)},
		{name: "divider", row: 10, col: 27, style: pal.Style(theme.Border, theme.Background, false)},
		{name: "number", row: 3, col: 61, style: pal.Style(theme.Text, theme.Background, false)},
		{name: "playing number", row: 8, col: 61, style: pal.Style(theme.Playing, theme.Background, false)},
		{name: "trail fill", row: 17, col: 26, style: pal.Style(theme.Text, theme.SurfaceAlt, true)},
		{name: "selection fill", row: 5, col: 28, style: pal.Style(theme.SelectionFg, theme.SelectionBg, true)},
	}

	for _, tt := range cells {
		assert.Equal(t, styleCode(t, tt.style), artistsStyleAtCol(t, rows[tt.row], tt.col), tt.name)
	}
}

// TestDrawArtistsFocus covers the selection following the focus into the Tracks column, with
// the Albums column becoming part of the way to it, and the columns right of the focus showing
// no cursor.
func TestDrawArtistsFocus(t *testing.T) {
	t.Parallel()

	pal := gofiPalette(t)
	s, _, _ := artistsBoardState(t)
	st := artistsPlaying()

	s.focus = artistsPaneTracks
	rows := strings.Split(artistsCanvas(t, s, &st).Render(), "\n")

	assert.Equal(t, styleCode(t, pal.Style(theme.Text, theme.SurfaceAlt, true)), styleAt(t, rows[5], "Mezzanine"))
	assert.Equal(t, styleCode(t, pal.Style(theme.SelectionFg, theme.SelectionBg, true)), styleAt(t, rows[3], "Angel"))
	assert.Equal(t, styleCode(t, pal.Style(theme.Accent, theme.Background, true)), styleAt(t, rows[1], "Tracks"))

	s.focus = artistsPaneArtists
	rows = strings.Split(artistsCanvas(t, s, &st).Render(), "\n")

	assert.Equal(t, styleCode(t, pal.Style(theme.Text, theme.Background, false)), styleAt(t, rows[5], "Mezzanine"),
		"a column right of the focus shows no cursor")
}

// TestDrawArtistsScrolls covers a column scrolling to keep its cursor in view, while the others
// keep their place.
func TestDrawArtistsScrolls(t *testing.T) {
	t.Parallel()

	s, _, _ := artistsBoardState(t)
	st := artistsPlaying()

	s.focus = artistsPaneArtists
	s.artistList = paging.Position{Cursor: 40, Offset: 0}

	rows := strings.Split(artistsCanvas(t, s, &st).Plain(), "\n")

	assert.Contains(t, rows[artistsRows(36)+table.HeaderRows], "Artist 40", "the cursor row is the last one shown")
	assert.Contains(t, rows[3], "Nick Drake", "the 18th artist is the first one shown")
	assert.Contains(t, rows[3], "Blue Lines")
}

// TestArtistsPanel covers the panel borders: a wide panel naming the source picker, a narrow one
// showing the source alone, and a view that has listed nothing showing no picker.
func TestArtistsPanel(t *testing.T) {
	t.Parallel()

	pal := gofiPalette(t)
	s, _, _ := artistsBoardState(t)

	wideSpec := artistsPanel(s, &sourceMenu{}, layout.FullMinWidth-sidebarWidth, pal)
	require.Len(t, wideSpec.Menus, 2)
	assert.Equal(t, sourcePrefix, wideSpec.Menus[0].Text)
	assert.Equal(t, "Local ▾", wideSpec.Menus[1].Text)
	assert.Equal(t, "336", wideSpec.Count)
	assert.Empty(t, wideSpec.Footer)

	narrow := artistsPanel(s, &sourceMenu{}, layout.CompactMinWidth, pal)
	require.Len(t, narrow.Menus, 1)
	assert.Equal(t, "Local ▾", narrow.Menus[0].Text)

	fresh, _ := newArtistsTest(t, artistsRows(36), artistsBoardBrowser())
	assert.Empty(t, artistsPanel(fresh, &sourceMenu{}, layout.CompactMinWidth, pal).Menus)
}

// TestArtistsPanes covers the columns splitting the inside of the panel in the board's shares,
// with a divider between each two and the last inside cell and row left free.
func TestArtistsPanes(t *testing.T) {
	t.Parallel()

	// tests lists the inside of a panel and the column and width of each of its columns.
	tests := []struct {
		name   string
		inside layout.Rect
		cols   [artistsColumns]int
		widths [artistsColumns]int
	}{
		{
			name: "120x36 board", inside: layout.Rect{Col: 25, Row: 2, Width: 94, Height: 27},
			cols: [artistsColumns]int{25, 52, 83}, widths: [artistsColumns]int{26, 30, 35},
		},
		{
			name: "80x24 compact", inside: layout.Rect{Col: 1, Row: 3, Width: 78, Height: 15},
			cols: [artistsColumns]int{1, 23, 48}, widths: [artistsColumns]int{21, 24, 30},
		},
		{
			name: "too narrow", inside: layout.Rect{Col: 1, Row: 3, Width: 2, Height: 0},
			cols: [artistsColumns]int{1, 2, 3}, widths: [artistsColumns]int{0, 0, 0},
		},
	}

	for _, tt := range tests {
		panes := artistsPanes(&tt.inside)

		for i, pane := range panes {
			assert.Equal(t, tt.cols[i], pane.Col, "%s column %d", tt.name, i)
			assert.Equal(t, tt.widths[i], pane.Width, "%s width %d", tt.name, i)
			assert.Equal(t, max(tt.inside.Height-1, 0), pane.Height, tt.name)
		}
	}
}

// TestArtistsTrackLine covers a track's line showing the number it is given and leaving out an
// unknown length, and marking only the track whose source and Ref the current item has.
func TestArtistsTrackLine(t *testing.T) {
	t.Parallel()

	track := artistsMezzanineTracks()[5]
	playing := track.Item()

	line := artistsTrackLine("6", &track, &playing)
	assert.Equal(t, []string{"6", "Dissolved Girl", "6:05"}, line.cells)
	assert.True(t, line.playing)

	other := playback.Item{Source: "server:1", Ref: track.Ref}
	assert.False(t, artistsTrackLine("6", &track, &other).playing, "the same Ref on another source")

	untagged := playback.Item{Source: sources.LocalKey, Ref: ""}
	track.Duration, track.Ref = 0, ""

	line = artistsTrackLine("6", &track, &untagged)
	assert.Equal(t, []string{"6", "Dissolved Girl", ""}, line.cells)
	assert.False(t, line.playing, "an item without a Ref marks no track")
}

// TestArtistsTracksDiscNumbers covers the Tracks column of an album of several discs: each track
// shows the number the album detail gives it, such as 2-3, in a number column wide enough for
// them, with the titles moved right to make room.
func TestArtistsTracksDiscNumbers(t *testing.T) {
	t.Parallel()

	s, _, _ := artistsBoardState(t)

	tracks := make([]sources.Track, 0, 6)
	for disc := 1; disc <= 2; disc++ {
		for number := 1; number <= 3; number++ {
			tracks = append(tracks, sources.Track{
				Source: sources.LocalKey, Ref: fmt.Sprintf("d%dt%d", disc, number), Title: fmt.Sprintf("Part %d", number),
				Disc: disc, Number: number, Duration: 3 * time.Minute,
			})
		}
	}

	s.tracks, s.tracksDone = tracks, true

	area := layout.Rect{Col: 0, Row: 0, Width: 36, Height: 10}
	col := s.column(artistsPaneTracks, &area, &playback.Item{})

	numbers := make([]string, 0, len(col.lines))
	for _, line := range col.lines {
		numbers = append(numbers, line.cells[0])
	}

	assert.Equal(t, []string{"1-1", "1-2", "1-3", "2-1", "2-2", "2-3"}, numbers)
	assert.Equal(t, 3, col.cells[0].width, "the number column fits a disc's numbers")
	assert.Equal(t, artistsTitleInset+1, col.cells[1].col, "the titles move right with it")
}
