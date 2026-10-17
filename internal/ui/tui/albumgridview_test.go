// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package tui

import (
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"

	"github.com/nicholas-fedor/gofi/internal/playback"
	"github.com/nicholas-fedor/gofi/internal/sources"
	"github.com/nicholas-fedor/gofi/internal/ui/theme"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/canvas"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/designtest"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/layout"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/paging"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/style"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/widget/table"
)

// gridBoard is the frame of the 120x36 grid board.
const gridBoard = "albums-grid-120x36.txt"

// gridBoardPanel is where the main panel sits on the 120x36 grid board, as on every board of
// the full layout.
var gridBoardPanel = layout.Rect{
	Col: sidebarWidth, Row: fullTop, Width: layout.FullMinWidth - sidebarWidth, Height: panelHeight(36),
}

// gridCanvas draws the grid into a canvas the size of the panel, with the panel at its top left.
//
// Parameters:
//   - t: the test.
//   - width: the width of the panel.
//   - height: the height of the panel.
//   - vw: the TUI state, whose Albums grid becomes grid.
//   - grid: the grid.
//
// Returns:
//   - *canvas.Canvas: the canvas.
func gridCanvas(t *testing.T, width, height int, vw *view, grid *albumGrid) *canvas.Canvas {
	t.Helper()

	pal := designtest.Palette(t)
	st := designtest.State()
	cv := canvas.New(width, height, pal.Base)

	vw.shelf.grid = *grid
	drawAlbumGrid(cv, &layout.Rect{Col: 0, Row: 0, Width: width, Height: height}, &st, vw, &vw.shelf, pal)

	return cv
}

// smallView returns the TUI state of the local files with albums, the cursor and nothing else.
//
// Parameters:
//   - albums: the albums.
//   - cursor: the cursor.
//
// Returns:
//   - view: the state.
func smallView(albums *paging.Window[sources.Album], cursor int) view {
	return view{
		shelf:  shelf{albums: albums, source: localName, albumList: paging.Position{Cursor: cursor, Offset: 0}},
		search: nil, artist: artistFilter{ref: "", name: ""}, lineup: nil,
		menu: sourceMenu{entries: nil, cursor: 0, open: false},
		tab:  tabAlbums, active: 0, cursor: 0, searching: false, typing: false,
	}
}

// TestDrawAlbumGridMatchesBoard covers the grid drawing the Albums panel of the 120x36 grid
// board cell for cell: the grid toggle in the border, two rows of five cards, the playing
// marker on Mezzanine, the outline around Moon Safari under the cursor, and the range of the
// cards in view in the bottom border.
func TestDrawAlbumGridMatchesBoard(t *testing.T) {
	t.Parallel()

	vw := designView(t, "albums-120x36-playing.txt")
	grid := newAlbumGrid(nil)
	cv := gridCanvas(t, gridBoardPanel.Width, gridBoardPanel.Height, &vw, &grid)

	assert.Equal(t, strings.Join(designtest.Region(t, gridBoard, &gridBoardPanel), "\n"), cv.Plain())
}

// TestDrawAlbumGridStyles covers the tokens of the grid board: the active grid toggle, the
// focus outline and accent title of the card under the cursor, the playing marker and title, the
// muted artist, the dim year and the art placeholder.
func TestDrawAlbumGridStyles(t *testing.T) {
	t.Parallel()

	pal := designtest.Palette(t)
	vw := designView(t, "albums-120x36-playing.txt")
	grid := newAlbumGrid(nil)
	rows := strings.Split(gridCanvas(t, gridBoardPanel.Width, gridBoardPanel.Height, &vw, &grid).Render(), "\n")

	// tests list a text on a rendered row with the style it is drawn in.
	tests := []struct {
		// name names the case.
		name string
		// text is the text to find.
		text string
		// style is the style of its first cell.
		style canvas.Style
		// row is the panel row the text is on.
		row int
	}{
		{"grid toggle", gridIcon + " Grid", pal.Style(theme.AccentFg, theme.Accent, true), 0},
		{"list toggle", listIcon + " List", pal.Style(theme.TextMuted, theme.SurfaceAlt, false), 0},
		{"cursor outline", style.CornerTopLeft, pal.Style(theme.BorderFocus, theme.Background, false), 1},
		{"cursor title", "Moon Safari", pal.Style(theme.Accent, theme.Background, true), 10},
		{"playing marker", style.GlyphPlaying, pal.Style(theme.Playing, theme.Background, false), 10},
		{"playing title", "Mezzanine", pal.Style(theme.Playing, theme.Background, true), 10},
		{"title", "Dummy", pal.Style(theme.Text, theme.Background, false), 10},
		{"artist", "Portishead", pal.Style(theme.TextMuted, theme.Background, false), 11},
		{"year", "1994", pal.Style(theme.TextDim, theme.Background, false), 12},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			assert.Equal(t, designtest.StyleCode(t, tt.style), designtest.StyleAt(t, rows[tt.row], tt.text))
		})
	}

	assert.Contains(t, rows[2], designtest.StyleCode(t, pal.Art), "the art takes the placeholder")
}

// TestDrawAlbumGridStates covers the cards no board shows, in a panel of three cards: albums
// still loading show the art placeholder and a dim ellipsis, the slots past the end stay blank,
// the loading and failure notes take the place of the first card that did not load and are cut
// at the panel's inside, and the playing album under the cursor keeps its marker.
func TestDrawAlbumGridStates(t *testing.T) {
	t.Parallel()

	// pageSize is small enough that a panel of three cards reaches the second page.
	const pageSize = 2

	pending := paging.NewWindow[sources.Album](pageSize)
	deliver(pending, 0, sources.Page[sources.Album]{Items: designAlbums()[:pageSize], Total: 5})

	loading := paging.NewWindow[sources.Album](pageSize)
	loading.Missing(0, 1)

	failed := paging.NewWindow[sources.Album](pageSize)
	deliver(failed, 0, sources.Page[sources.Album]{Items: designAlbums()[:pageSize], Total: sources.TotalUnknown})
	failPage(failed, 1)

	// tests list a listing and a cursor with cells of the panel's rows.
	tests := []struct {
		// name names the case.
		name string
		// albums is the listing.
		albums *paging.Window[sources.Album]
		// want maps a panel row to the cells expected from a column on.
		want map[int]map[int]string
		// cursor is the album under the cursor.
		cursor int
	}{
		{"loading albums", pending, map[int]map[int]string{
			10: {2: style.GlyphPending + "   ", 21: style.GlyphPending + "   ", 40: strings.Repeat(" ", 18)},
			14: {49: "4–5 of 5"},
		}, 3},
		{"first page loading", loading, map[int]map[int]string{
			1:  {2: style.GlyphLoading + loadingCopy + localName + style.GlyphPending},
			10: {2: strings.Repeat(" ", 56)},
		}, 0},
		{"page failed", failed, map[int]map[int]string{
			1:  {40: "× load failed · ctr", 59: style.EdgeVertical},
			10: {2: "▶ Mezzanine", 21: "Dummy"},
		}, 0},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			vw := smallView(tt.albums, tt.cursor)
			grid := newAlbumGrid(nil)
			rows := strings.Split(gridCanvas(t, 60, 15, &vw, &grid).Plain(), "\n")

			for row, cells := range tt.want {
				for col, text := range cells {
					runes := []rune(rows[row])

					assert.Equal(t, text, string(runes[col:col+len([]rune(text))]), "row %d from column %d", row, col)
				}
			}
		})
	}
}

// TestDrawAlbumGridPlayingCursor covers the playing album under the cursor: the outline and the
// accent title mark the cursor, and the marker keeps the playing color.
func TestDrawAlbumGridPlayingCursor(t *testing.T) {
	t.Parallel()

	pal := designtest.Palette(t)
	vw := designView(t, "albums-120x36-playing.txt")
	vw.shelf.albumList.Cursor = 0
	grid := newAlbumGrid(nil)
	rows := strings.Split(gridCanvas(t, gridBoardPanel.Width, gridBoardPanel.Height, &vw, &grid).Render(), "\n")

	assert.Equal(t, designtest.StyleCode(t, pal.Style(theme.Accent, theme.Background, true)), designtest.StyleAt(t, rows[10], "Mezzanine"))
	assert.Equal(t, designtest.StyleCode(t, pal.Style(theme.Playing, theme.Background, false)), designtest.StyleAt(t, rows[10], style.GlyphPlaying))
	assert.Equal(t, designtest.StyleCode(t, pal.Style(theme.BorderFocus, theme.Background, false)), designtest.StyleAt(t, rows[1], style.CornerTopLeft))
}

// TestDrawAlbumGridScroll covers the grid drawing from its first visible row while it keeps the
// cursor in view, and from the cursor's row when the first row has left the cursor behind, with
// the range in the bottom border following it.
func TestDrawAlbumGridScroll(t *testing.T) {
	t.Parallel()

	// tests list a cursor and a first row with the first title and range drawn.
	tests := []struct {
		// name names the case.
		name string
		// title is the first card's title.
		title string
		// footer is the range in the bottom border.
		footer string
		// cursor is the album under the cursor.
		cursor int
		// top is the grid's first visible row.
		top int
	}{
		{"scrolled", "Kid A", "6–15 of 1,046", 7, 1},
		{"cursor above the first row", style.GlyphPlaying + " Mezzanine", "1–10 of 1,046", 2, 1},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			vw := designView(t, "albums-120x36-playing.txt")
			vw.shelf.albumList.Cursor = tt.cursor
			grid := newAlbumGrid(nil)
			grid.top = tt.top
			rows := strings.Split(gridCanvas(t, gridBoardPanel.Width, gridBoardPanel.Height, &vw, &grid).Plain(), "\n")

			assert.True(t, strings.HasPrefix(string([]rune(rows[10])[2:]), tt.title), "first title on %q", rows[10])
			assert.Contains(t, rows[len(rows)-1], tt.footer)
		})
	}
}

// TestDrawAlbumGridSourceMenu covers the source menu hanging over the grid while it is open, as
// it does over the list.
func TestDrawAlbumGridSourceMenu(t *testing.T) {
	t.Parallel()

	vw := designView(t, "albums-120x36-source-menu.txt")
	grid := newAlbumGrid(nil)
	plain := gridCanvas(t, gridBoardPanel.Width, gridBoardPanel.Height, &vw, &grid).Plain()

	for _, entry := range designMenu() {
		assert.Contains(t, plain, entry.name)
	}
}

// TestAlbumCardCell covers a card reading the cells a row holds and nothing for the cells a row
// still loading lacks.
func TestAlbumCardCell(t *testing.T) {
	t.Parallel()

	playing := playback.Item{}
	album := designAlbums()[1]
	row := albumRow(&album, &playing, time.Time{})
	short := table.Row{Cells: []string{style.GlyphPending}, Note: nil, Playing: false, Pending: true}

	assert.Equal(t, "Dummy", albumCardCell(&row, cellTitle))
	assert.Equal(t, "Portishead", albumCardCell(&row, cellArtist))
	assert.Equal(t, "1994", albumCardCell(&row, cellYear))
	assert.Empty(t, albumCardCell(&short, cellArtist))
}
