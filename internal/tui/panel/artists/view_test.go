// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package artists

import (
	"fmt"
	"strings"
	"testing"
	"time"

	"github.com/charmbracelet/x/ansi"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/internal/catalog"
	"github.com/nicholas-fedor/gofi/internal/playback"
	"github.com/nicholas-fedor/gofi/internal/playback/queue"
	"github.com/nicholas-fedor/gofi/internal/source"
	"github.com/nicholas-fedor/gofi/internal/tui/components/table"
	"github.com/nicholas-fedor/gofi/internal/tui/designtest"
	"github.com/nicholas-fedor/gofi/internal/tui/designtest/library"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/canvas"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/layout"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/style"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/theme"
	"github.com/nicholas-fedor/gofi/internal/tui/panel/artists/column"
	"github.com/nicholas-fedor/gofi/internal/tui/panel/view"
)

// artistsPlaying returns the playback state of the Artists board, Dissolved Girl playing from the
// local files.
//
// Returns:
//   - playback.State: the state.
func artistsPlaying() playback.State {
	item := queue.ItemOf(library.MezzanineTracks()[5])

	return playback.State{
		Queue:    []queue.Entry{{ID: 1, Item: item}},
		Current:  1,
		Position: designtest.MinSec(2, 7),
		Duration: item.Duration,
		Volume:   0.72,
		Status:   playback.StatusPlaying,
		Repeat:   queue.RepeatAll,
	}
}

// noFavorites marks no row as a favorite.
type noFavorites struct{}

// favoriteRefs marks the rows whose Refs it holds as favorites.
type favoriteRefs map[string]bool

// Both take the place of the caller's favorites.
var (
	_ view.Marks = noFavorites{}
	_ view.Marks = favoriteRefs{}
)

// Artists board geometry. That is the main panel of the full layout at 120x36.
const (
	// boardCol is the column of the board's main panel, right of the 24-cell sidebar.
	boardCol = 24
	// boardRow is the row of the board's main panel, below the header.
	boardRow = 1
	// boardWidth is the width of the board's main panel.
	boardWidth = 96
	// boardHeight is the height of the board's main panel.
	boardHeight = 29
	// boardRows is how many list rows each column shows on the board.
	boardRows = 24
)

// Album reports no favorite.
//
// Returns:
//   - bool: always false.
func (noFavorites) Album(*catalog.Album) bool { return false }

// Artist reports no favorite.
//
// Returns:
//   - bool: always false.
func (noFavorites) Artist(*catalog.Artist) bool { return false }

// Track reports no favorite.
//
// Returns:
//   - bool: always false.
func (noFavorites) Track(*catalog.Track) bool { return false }

// Queued reports that no queue entry is a favorite.
//
// Returns:
//   - bool: always false.
func (noFavorites) Queued(*queue.Item) bool { return false }

// Album reports whether the album's Ref is a favorite.
//
// Parameters:
//   - album: the album.
//
// Returns:
//   - bool: whether it is.
func (f favoriteRefs) Album(album *catalog.Album) bool { return f[album.Ref] }

// Artist reports whether the artist's Ref is a favorite.
//
// Parameters:
//   - artist: the artist.
//
// Returns:
//   - bool: whether it is.
func (f favoriteRefs) Artist(artist *catalog.Artist) bool { return f[artist.Ref] }

// Track reports whether the track's Ref is a favorite.
//
// Parameters:
//   - track: the track.
//
// Returns:
//   - bool: whether it is.
func (f favoriteRefs) Track(track *catalog.Track) bool { return f[track.Ref] }

// Queued reports whether a queue entry's Ref is a favorite.
//
// Parameters:
//   - item: the queue entry.
//
// Returns:
//   - bool: whether it is.
func (f favoriteRefs) Queued(item *queue.Item) bool { return f[item.Ref] }

// boardMenus returns the source picker the board's top border shows, with the local files named in
// the wide panel.
//
// Parameters:
//   - pal: the styles to draw with.
//
// Returns:
//   - []style.Segment: the picker after its label.
func boardMenus(pal *style.Palette) []style.Segment {
	return []style.Segment{
		{Style: pal.Style(theme.TextDim, theme.Background, false), Text: "source "},
		{Style: pal.Style(theme.TextMuted, theme.Background, false), Text: "Local" + style.MenuArrow},
	}
}

// artistsCanvas draws the Artists panel at the canvas origin, at the size of the full layout's main
// panel at 120x36, with the board's source picker and no favorites.
//
// Parameters:
//   - t: the test.
//   - s: the view.
//   - st: the playback state.
//
// Returns:
//   - *canvas.Canvas: the canvas, the size of the panel.
func artistsCanvas(t *testing.T, s *State, st *playback.State) *canvas.Canvas {
	t.Helper()

	return artistsCanvasWith(t, s, st, noFavorites{})
}

// artistsCanvasWith draws the Artists panel alone at the canvas origin, at the size of the full
// layout's main panel at 120x36, with the board's source picker and the marks passed in marking the
// favorites.
//
// Parameters:
//   - t: the test.
//   - s: the view.
//   - st: the playback state.
//   - favs: marks the favorites.
//
// Returns:
//   - *canvas.Canvas: the canvas.
func artistsCanvasWith(t *testing.T, s *State, st *playback.State, favs view.Marks) *canvas.Canvas {
	t.Helper()

	pal := designtest.Palette(t)
	area := layout.Rect{Col: 0, Row: 0, Width: boardWidth, Height: boardHeight}
	cv := canvas.New(area.Width, area.Height, pal.Base)

	frame := view.Frame{Playback: st, Marks: favs, Control: nil}

	s.Draw(cv, &area, &frame, pal)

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
// board cell for cell. It has Massive Attack under the artist cursor, its albums with Mezzanine in
// focus, and the tracks of Mezzanine with Dissolved Girl playing.
func TestDrawArtistsMatchesBoard(t *testing.T) {
	t.Parallel()

	area := layout.Rect{Col: boardCol, Row: boardRow, Width: boardWidth, Height: boardHeight}
	want := designtest.Region(t, "artists-120x36.txt", &area)
	s, _, _ := artistsBoardState(t)
	st := artistsPlaying()
	rows := strings.Split(artistsCanvas(t, s, &st).Plain(), "\n")

	require.Len(t, rows, len(want))

	for i, row := range rows {
		assert.Equal(t, want[i], row, "board row %d", boardRow+i)
	}
}

// TestDrawArtistsStyles covers the colors of the columns:
//   - the column in focus has the accent header and rule and the selection on its cursor row.
//   - the column left of it has its cursor row on the alternate surface.
//   - the playing track is in the playing color.
//
// Years and lengths are muted, and the playing title is bold. The Artists board draws them dim and
// regular.
func TestDrawArtistsStyles(t *testing.T) {
	t.Parallel()

	pal := designtest.Palette(t)
	s, _, _ := artistsBoardState(t)
	st := artistsPlaying()
	rows := strings.Split(artistsCanvas(t, s, &st).Render(), "\n")

	// tests lists a row, the text on it, and the style the text takes.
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
		assert.Equal(t, designtest.StyleCode(t, tt.style), designtest.StyleAt(t, rows[tt.row], tt.text), tt.name)
	}

	// cells lists cells the text search cannot find, which are the rules, the dividers, and the
	// fills.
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
		{name: "trail fill", row: 17, col: 25, style: pal.Style(theme.Text, theme.SurfaceAlt, true)},
		{name: "scrollbar track", row: 17, col: 26, style: pal.Style(theme.SurfaceAlt, theme.Background, false)},
		{name: "selection fill", row: 5, col: 28, style: pal.Style(theme.SelectionFg, theme.SelectionBg, true)},
	}

	for _, tt := range cells {
		assert.Equal(t, designtest.StyleCode(t, tt.style), artistsStyleAtCol(t, rows[tt.row], tt.col), tt.name)
	}
}

// TestDrawArtistsFocus covers the selection following the focus into the Tracks column. The
// Albums column becomes part of the way to it. The columns right of the focus show no cursor.
func TestDrawArtistsFocus(t *testing.T) {
	t.Parallel()

	pal := designtest.Palette(t)
	s, _, _ := artistsBoardState(t)
	st := artistsPlaying()

	s.focus = paneTracks
	rows := strings.Split(artistsCanvas(t, s, &st).Render(), "\n")

	assert.Equal(t, designtest.StyleCode(t, pal.Style(theme.Text, theme.SurfaceAlt, true)), designtest.StyleAt(t, rows[5], "Mezzanine"))
	assert.Equal(t, designtest.StyleCode(t, pal.Style(theme.SelectionFg, theme.SelectionBg, true)), designtest.StyleAt(t, rows[3], "Angel"))
	assert.Equal(t, designtest.StyleCode(t, pal.Style(theme.Accent, theme.Background, true)), designtest.StyleAt(t, rows[1], "Tracks"))

	s.focus = paneArtists
	rows = strings.Split(artistsCanvas(t, s, &st).Render(), "\n")

	assert.Equal(t, designtest.StyleCode(t, pal.Style(theme.Text, theme.Background, false)), designtest.StyleAt(t, rows[5], "Mezzanine"),
		"a column right of the focus shows no cursor")
}

// TestDrawArtistsScrolls covers a column scrolling to keep its cursor in view, while the others
// keep their place.
func TestDrawArtistsScrolls(t *testing.T) {
	t.Parallel()

	s, _, _ := artistsBoardState(t)
	st := artistsPlaying()

	s.focus = paneArtists
	s.artists.Point(40)

	rows := strings.Split(artistsCanvas(t, s, &st).Plain(), "\n")

	assert.Contains(t, rows[boardRows+table.HeaderRows], "Artist 40", "the cursor row is the last one shown")
	assert.Contains(t, rows[3], "Nick Drake", "the 18th artist is the first one shown")
	assert.Contains(t, rows[3], "Blue Lines")
}

// TestPanelOf covers the panel borders. They have the title with the artist count, no footer, and
// the source picker the caller gives.
func TestPanelOf(t *testing.T) {
	t.Parallel()

	pal := designtest.Palette(t)
	s, _, _ := artistsBoardState(t)

	spec := panelOf(s, boardMenus(pal))
	assert.Equal(t, title, spec.Title)
	assert.Equal(t, "336", spec.Count)
	assert.Empty(t, spec.Footer)
	assert.Equal(t, boardMenus(pal), spec.Menus)
}

// TestArtistsPanes covers the columns splitting the inside of the panel in the board's shares, with
// a divider between each two and the last inside cell and row left free.
func TestArtistsPanes(t *testing.T) {
	t.Parallel()

	// tests lists the inside of a panel and the column and width of each of its columns.
	tests := []struct {
		name   string
		inside layout.Rect
		cols   [columnCount]int
		widths [columnCount]int
	}{
		{
			name: "120x36 board", inside: layout.Rect{Col: 25, Row: 2, Width: 94, Height: 27},
			cols: [columnCount]int{25, 52, 83}, widths: [columnCount]int{26, 30, 35},
		},
		{
			name: "80x24 compact", inside: layout.Rect{Col: 1, Row: 3, Width: 78, Height: 15},
			cols: [columnCount]int{1, 23, 48}, widths: [columnCount]int{21, 24, 30},
		},
		{
			name: "too narrow", inside: layout.Rect{Col: 1, Row: 3, Width: 2, Height: 0},
			cols: [columnCount]int{1, 2, 3}, widths: [columnCount]int{0, 0, 0},
		},
	}

	for _, tt := range tests {
		panes := panesOf(&tt.inside)

		for i, pane := range panes {
			assert.Equal(t, tt.cols[i], pane.Col, "%s column %d", tt.name, i)
			assert.Equal(t, tt.widths[i], pane.Width, "%s width %d", tt.name, i)
			assert.Equal(t, max(tt.inside.Height-1, 0), pane.Height, tt.name)
		}
	}
}

// TestArtistsTrackLine covers a track's line showing the number it is given and leaving out an
// unknown length. Only the track whose source and Ref the current item has is marked.
func TestArtistsTrackLine(t *testing.T) {
	t.Parallel()

	track := library.MezzanineTracks()[5]
	playing := queue.ItemOf(track)

	line := column.TrackLine("6", &track, &playing)
	assert.Equal(t, []string{"6", "Dissolved Girl", "6:05"}, line.Cells)
	assert.True(t, line.Playing)

	other := queue.Item{Source: "server:1", Ref: track.Ref}
	assert.False(t, column.TrackLine("6", &track, &other).Playing, "the same Ref on another source")

	untagged := queue.Item{Source: source.LocalKey, Ref: ""}
	track.Duration, track.Ref = 0, ""

	line = column.TrackLine("6", &track, &untagged)
	assert.Equal(t, []string{"6", "Dissolved Girl", ""}, line.Cells)
	assert.False(t, line.Playing, "an item without a Ref marks no track")
}

// TestArtistsTracksDiscNumbers covers the Tracks column of an album of several discs. Each track
// shows the number the album detail gives it, such as 2-3. The number column is wide enough for
// them, and the titles move right to make room.
func TestArtistsTracksDiscNumbers(t *testing.T) {
	t.Parallel()

	s, _, _ := artistsBoardState(t)

	tracks := make([]catalog.Track, 0, 6)
	for disc := 1; disc <= 2; disc++ {
		for number := 1; number <= 3; number++ {
			tracks = append(tracks, catalog.Track{
				Source: source.LocalKey, Ref: fmt.Sprintf("d%dt%d", disc, number), Title: fmt.Sprintf("Part %d", number),
				Disc: disc, Number: number, Duration: 3 * time.Minute,
			})
		}
	}

	s.tracks, s.tracksDone = tracks, true

	area := layout.Rect{Col: 0, Row: 0, Width: 36, Height: 10}
	col := s.columnOf(paneTracks, &area, &queue.Item{})

	numbers := make([]string, 0, len(col.Lines))
	for _, line := range col.Lines {
		numbers = append(numbers, line.Cells[0])
	}

	assert.Equal(t, []string{"1-1", "1-2", "1-3", "2-1", "2-2", "2-3"}, numbers)
	assert.Equal(t, 3, col.Cells[0].Width, "the number column fits a disc's numbers")
	assert.Equal(t, column.TitleInset+1, col.Cells[1].Col, "the titles move right with it")
}
