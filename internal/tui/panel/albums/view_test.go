// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package albums

import (
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"

	"github.com/nicholas-fedor/gofi/internal/catalog"
	"github.com/nicholas-fedor/gofi/internal/playback/queue"
	"github.com/nicholas-fedor/gofi/internal/tui/components/grid"
	"github.com/nicholas-fedor/gofi/internal/tui/components/list"
	"github.com/nicholas-fedor/gofi/internal/tui/designtest"
	"github.com/nicholas-fedor/gofi/internal/tui/designtest/library"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/canvas"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/keymap"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/layout"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/style"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/theme"
	"github.com/nicholas-fedor/gofi/internal/tui/panel/view"
)

// favoriteRefs marks the albums and the tracks whose Refs it holds as favorites.
type favoriteRefs map[string]bool

// gridBoard is the frame of the 120x36 grid board.
const gridBoard = "albums-grid-120x36.txt"

// cardRowHeight is the height of a card with its outline, from the 120x36 grid board.
const cardRowHeight = 13

// The fake serves the view's marks.
var _ view.Marks = favoriteRefs{}

// gridBoardPanel is the place of the main panel on the 120x36 grid board, as on every board of the
// full layout.
var gridBoardPanel = layout.Rect{Col: 24, Row: 1, Width: fullWidth, Height: fullHeight}

// Album reports whether the album's Ref is a favorite.
//
// Parameters:
//   - album: the album.
//
// Returns:
//   - bool: whether it is.
func (f favoriteRefs) Album(album *catalog.Album) bool { return f[album.Ref] }

// Artist reports that no artist is a favorite.
//
// Returns:
//   - bool: always false.
func (favoriteRefs) Artist(*catalog.Artist) bool { return false }

// Queued reports that no queue entry is a favorite.
//
// Returns:
//   - bool: always false.
func (favoriteRefs) Queued(*queue.Item) bool { return false }

// Track reports whether the track's Ref is a favorite.
//
// Parameters:
//   - track: the track.
//
// Returns:
//   - bool: whether it is.
func (f favoriteRefs) Track(track *catalog.Track) bool { return f[track.Ref] }

// drawPanel draws the view into a canvas the size of a panel, with the panel at its top left, the
// board's playback state, no covers, and marks marking the favorites.
//
// Parameters:
//   - t: the test.
//   - s: the view.
//   - width: the width of the panel.
//   - height: the height of the panel.
//   - marks: which rows are favorites.
//
// Returns:
//   - *canvas.Canvas: the canvas.
func drawPanel(t *testing.T, s *State, width, height int, marks view.Marks) *canvas.Canvas {
	t.Helper()

	pal := designtest.Palette(t)
	st := designtest.State()
	cv := canvas.New(width, height, pal.Base)
	frame := view.Frame{Playback: &st, Marks: marks, Control: nil, Covers: noCovers{}}

	s.Draw(cv, &layout.Rect{Col: 0, Row: 0, Width: width, Height: height}, &frame, pal)

	return cv
}

// listCanvas draws the view's list into a canvas the size of a panel, with the panel at its top
// left and no favorites.
//
// Parameters:
//   - t: the test.
//   - s: the view.
//   - width: the panel's width in cells.
//   - height: the panel's height in cells.
//
// Returns:
//   - *canvas.Canvas: the canvas.
func listCanvas(t *testing.T, s *State, width, height int) *canvas.Canvas {
	t.Helper()

	return drawPanel(t, s, width, height, noMarks{})
}

// TestDrawMatchesBoard covers the list drawing the Albums panel of the 120x36 board and of the
// compact board at 80x24 cell for cell:
//   - the title and count, the toolbar, and the pickers.
//   - the columns the panel's width fits.
//   - the playing marker on Mezzanine and the cursor on Moon Safari.
//   - the range of the rows in view in the bottom border.
func TestDrawMatchesBoard(t *testing.T) {
	t.Parallel()

	// tests lists each board with where its Albums panel sits and the rows its list shows.
	tests := []struct {
		board string
		panel layout.Rect
		rows  int
	}{
		{board: "albums-120x36-playing.txt", panel: layout.Rect{Col: 24, Row: 1, Width: fullWidth, Height: fullHeight}, rows: fullRows},
		{board: "compact-albums-80x24.txt", panel: layout.Rect{Col: 0, Row: 2, Width: compactWidth, Height: compactHeight}, rows: compactRows},
	}

	for _, tt := range tests {
		t.Run(tt.board, func(t *testing.T) {
			t.Parallel()

			s, _ := boardState(t)
			s.Resize(panel(tt.panel.Width, tt.panel.Height))

			got := listCanvas(t, s, tt.panel.Width, tt.panel.Height).Plain()

			assert.Equal(t, strings.Join(designtest.Region(t, tt.board, &tt.panel), "\n"), got)
		})
	}
}

// TestDrawFavorites covers each favorite album taking the favorite's mark in its marker cell.
func TestDrawFavorites(t *testing.T) {
	t.Parallel()

	s, _ := boardState(t)
	rows := strings.Split(drawPanel(t, s, fullWidth, fullHeight, favoriteRefs{"1": true}).Plain(), "\n")

	assert.True(t, strings.HasPrefix(rows[4], style.EdgeVertical+style.GlyphFavorite), rows[4])
	assert.False(t, strings.HasPrefix(rows[5], style.EdgeVertical+style.GlyphFavorite), rows[5])
}

// TestDrawZones covers the zones of the list:
//   - a row per album in view.
//   - the List and Grid buttons.
//   - the titles of the columns that name an order the source offers, which the length's and the
//     genre's do not.
func TestDrawZones(t *testing.T) {
	t.Parallel()

	s, _ := boardState(t)
	cv := listCanvas(t, s, 136, 43)

	tags := map[any]bool{}
	for _, zone := range cv.Zones() {
		tags[zone.Tag] = true
	}

	assert.True(t, tags[rowZone{Index: 0}])
	assert.True(t, tags[toggleZone{Grid: false}])
	assert.True(t, tags[toggleZone{Grid: true}])

	for _, order := range []catalog.AlbumSort{catalog.SortName, catalog.SortArtist, catalog.SortYear, catalog.SortAdded} {
		assert.True(t, tags[columnZone{Order: order}], order.String())
	}

	assert.False(t, tags[columnZone{Order: catalog.SortPlays}], "the local files offer no play counts")
}

// TestDrawGrid covers Draw showing the grid while it is on, with its toggle active.
func TestDrawGrid(t *testing.T) {
	t.Parallel()

	pal := designtest.Palette(t)
	s, _ := boardState(t)
	showGrid(s, fullWidth, fullHeight)
	cv := listCanvas(t, s, fullWidth, fullHeight)
	top := strings.Split(cv.Plain(), "\n")

	at := canvas.Width(top[0][:strings.Index(top[0], "Grid")])

	assert.Contains(t, top[0], "▦ Grid", "the toolbar shows")
	assert.Contains(t, top[len(top)-1], "1–10 of 1,046")
	assert.Equal(t, pal.Style(theme.AccentFg, theme.Accent, true), cv.StyleAt(at, 0), "the Grid button is active")
}

// TestEnds covers the rows of the Albums view's listing that show no album, such as the loading row
// with the source's name.
func TestEnds(t *testing.T) {
	t.Parallel()

	s, _ := newState(t, &library.AlbumsBrowser{}, nil)

	assert.Equal(t, &grid.Ends{Last: nil, Loading: loadingCopy + "Local", Empty: emptyCopy}, s.ends())
	assert.Equal(t, &grid.Head{Title: title, Menus: nil, CountCells: countCells, Grid: true}, headOf(&look{favorites: nil, cover: nil, menus: nil}, true))
}

// gridCanvas draws the view's grid into a canvas the size of the panel, with the panel at its top
// left and the board's pickers in its top border.
//
// Parameters:
//   - t: the test.
//   - width: the width of the panel.
//   - height: the height of the panel.
//   - s: the view, with its grid showing.
//
// Returns:
//   - *canvas.Canvas: the canvas.
func gridCanvas(t *testing.T, width, height int, s *State) *canvas.Canvas {
	t.Helper()

	showGrid(s, width, height)

	return listCanvas(t, s, width, height)
}

// showGrid shows the view's grid fitted to a panel.
//
// Parameters:
//   - s: the view.
//   - width: the width of the panel, including its border.
//   - height: the height of the panel, including its border.
func showGrid(s *State, width, height int) {
	s.grid.Fit(width, height)

	if !s.grid.On() {
		s.grid.Key(keymap.ViewToggle, s.albums)
	}
}

// scrollGrid scrolls the grid of a panel so its first visible card row is top, and keeps the cursor
// where it is.
//
// Parameters:
//   - t: the test.
//   - s: the view.
//   - width: the width of the panel, including its border.
//   - height: the height of the panel, including its border.
//   - top: the first visible card row.
func scrollGrid(t *testing.T, s *State, width, height, top int) {
	t.Helper()

	showGrid(s, width, height)

	cursor := s.albums.Cursor()
	cols, rows := gridShape(t, s, width, height)

	s.grid.Point(s.albums, (top+rows-1)*cols)
	s.albums.Point(cursor)
}

// gridShape returns how many cards across and how many card rows the Albums grid draws in a panel.
//
// Parameters:
//   - t: the test.
//   - s: the view, with its grid showing.
//   - width: the width of the panel, including its border.
//   - height: the height of the panel, including its border.
//
// Returns:
//   - cols: the cards across.
//   - rows: the card rows down.
func gridShape(t *testing.T, s *State, width, height int) (cols, rows int) {
	t.Helper()

	across, down := map[int]bool{}, map[int]bool{}

	for _, zone := range listCanvas(t, s, width, height).Zones() {
		if _, ok := zone.Tag.(cardZone); ok {
			across[zone.Cells.Col], down[zone.Cells.Row] = true, true
		}
	}

	return len(across), len(down)
}

// smallState returns the Albums view of the local files with only albums and the cursor set.
//
// Parameters:
//   - t: the test.
//   - albums: the albums.
//   - cursor: the cursor.
//
// Returns:
//   - *State: the view.
func smallState(t *testing.T, albums *list.List[catalog.Album], cursor int) *State {
	t.Helper()

	s, _ := newState(t, &library.AlbumsBrowser{}, nil)
	s.albums = albums
	s.albums.Point(cursor)

	return s
}

// TestDrawAlbumGridMatchesBoard covers the grid drawing the Albums panel of the 120x36 grid
// board cell for cell:
//   - the grid toggle in the border.
//   - two rows of five cards.
//   - the playing marker on Mezzanine.
//   - the outline around Moon Safari under the cursor.
//   - the range of the cards in view in the bottom border.
func TestDrawAlbumGridMatchesBoard(t *testing.T) {
	t.Parallel()

	s, _ := boardState(t)
	cv := gridCanvas(t, gridBoardPanel.Width, gridBoardPanel.Height, s)

	assert.Equal(t, strings.Join(designtest.Region(t, gridBoard, &gridBoardPanel), "\n"), cv.Plain())
}

// TestDrawAlbumGridStyles covers the tokens of the grid board:
//   - the active grid toggle.
//   - the focus outline and accent title of the card under the cursor.
//   - the playing marker and title.
//   - the muted artist, the dim year, and the art placeholder.
func TestDrawAlbumGridStyles(t *testing.T) {
	t.Parallel()

	pal := designtest.Palette(t)
	s, _ := boardState(t)
	rows := strings.Split(gridCanvas(t, gridBoardPanel.Width, gridBoardPanel.Height, s).Render(), "\n")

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
		{"grid toggle", "▦ Grid", pal.Style(theme.AccentFg, theme.Accent, true), 0},
		{"list toggle", "≡ List", pal.Style(theme.TextMuted, theme.SurfaceAlt, false), 0},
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

// TestDrawAlbumGridStates covers the cards that are on no board, in a panel of three cards:
//   - albums still loading show the art placeholder and a dim ellipsis.
//   - the slots past the end are blank.
//   - the loading and failure notes take the place of the first card that did not load.
func TestDrawAlbumGridStates(t *testing.T) {
	t.Parallel()

	albums := library.BoardAlbums()

	// pending has its first page loaded and two albums of its second page still loading.
	pending := listOf(pagerOf(albums, catalog.DefaultPageSize+4))
	landAll(t, pending, pending.Load(t.Context(), testGen))
	pending.Point(catalog.DefaultPageSize + 2)
	_ = pending.LoadAround(t.Context(), testGen, 1)

	loading := listOf(pagerOf(albums, library.AlbumsCount))
	_ = loading.Load(t.Context(), testGen)

	// failed has its first page loaded and its second page failed.
	failed := listOf(pagerOf(albums, catalog.TotalUnknown, 1))
	landAll(t, failed, failed.Load(t.Context(), testGen))
	failed.Point(catalog.DefaultPageSize - 1)
	landAll(t, failed, failed.LoadAround(t.Context(), testGen, 1))

	// tests list a listing and a cursor with cells of the panel's rows.
	tests := []struct {
		// name names the case.
		name string
		// albums is the listing.
		albums *list.List[catalog.Album]
		// want maps a panel row to the cells expected from a column on.
		want map[int]map[int]string
		// cursor is the album under the cursor.
		cursor int
	}{
		{"loading albums", pending, map[int]map[int]string{
			10: {2: "    ", 21: "    ", 40: strings.Repeat(" ", 18)},
			14: {43: "103–104 of 104"},
		}, catalog.DefaultPageSize + 2},
		{"first page loading", loading, map[int]map[int]string{
			1:  {2: style.GlyphLoading + loadingCopy + "Local" + style.GlyphPending},
			10: {2: strings.Repeat(" ", 56)},
		}, 0},
		{"page failed", failed, map[int]map[int]string{
			1: {21: "× load failed · ctrl+r"},
		}, catalog.DefaultPageSize - 1},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			rows := strings.Split(gridCanvas(t, 60, 15, smallState(t, tt.albums, tt.cursor)).Plain(), "\n")

			for row, cells := range tt.want {
				for col, text := range cells {
					runes := []rune(rows[row])

					assert.Equal(t, text, string(runes[col:col+len([]rune(text))]), "row %d from column %d", row, col)
				}
			}
		})
	}
}

// TestDrawAlbumGridNoteCut covers a failure note wider than the panel, in a panel one card wide and
// two cards tall.
//
// The note takes the place of the first album that did not load, under the last one that did. It is
// cut before the panel's last column because the scrollbar runs there, and the cut leaves the
// border whole. The cut falls within a part of the note or where one ends.
func TestDrawAlbumGridNoteCut(t *testing.T) {
	t.Parallel()

	// height fits two cards down, at 13 rows tall.
	const height = 28

	// tests list panels one card across with the part of the note each shows.
	tests := []struct {
		// name names the case.
		name string
		// note is the part of the note the panel shows.
		note string
		// width is the width of the panel, including its border.
		width int
	}{
		{"within a part", "× load failed · c", 21},
		{"where a part ends", "× load failed", 17},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			failed := listOf(pagerOf(library.BoardAlbums(), catalog.TotalUnknown, 1))
			landAll(t, failed, failed.Load(t.Context(), testGen))
			failed.Point(catalog.DefaultPageSize - 1)
			landAll(t, failed, failed.LoadAround(t.Context(), testGen, 1))

			s := smallState(t, failed, catalog.DefaultPageSize-1)
			scrollGrid(t, s, tt.width, height, catalog.DefaultPageSize-1)
			rows := strings.Split(gridCanvas(t, tt.width, height, s).Plain(), "\n")
			row := []rune(rows[1+cardRowHeight])

			assert.Equal(t, tt.note, string(row[2:tt.width-2]), "the note is cut before the scrollbar")
			assert.Equal(t, "▐", string(row[tt.width-2]), "the scrollbar runs in the last column")
			assert.Equal(t, style.EdgeVertical, string(row[tt.width-1]), "the border stays whole")
		})
	}
}

// TestDrawAlbumGridPlayingCursor covers the playing album under the cursor, where the outline and
// the accent title mark the cursor and the marker keeps the playing color.
func TestDrawAlbumGridPlayingCursor(t *testing.T) {
	t.Parallel()

	pal := designtest.Palette(t)
	s, _ := boardState(t)
	s.albums.Point(0)
	rows := strings.Split(gridCanvas(t, gridBoardPanel.Width, gridBoardPanel.Height, s).Render(), "\n")

	assert.Equal(t, designtest.StyleCode(t, pal.Style(theme.Accent, theme.Background, true)), designtest.StyleAt(t, rows[10], "Mezzanine"))
	assert.Equal(t, designtest.StyleCode(t, pal.Style(theme.Playing, theme.Background, false)), designtest.StyleAt(t, rows[10], style.GlyphPlaying))
	assert.Equal(t, designtest.StyleCode(t, pal.Style(theme.BorderFocus, theme.Background, false)), designtest.StyleAt(t, rows[1], style.CornerTopLeft))
}

// TestDrawAlbumGridScroll covers the grid drawing from its first visible row while it keeps the
// cursor in view. It draws from the cursor's row when the first row has left the cursor behind.
// The range in the bottom border follows it.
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

			s, _ := boardState(t)
			s.albums.Point(tt.cursor)
			scrollGrid(t, s, gridBoardPanel.Width, gridBoardPanel.Height, tt.top)
			rows := strings.Split(gridCanvas(t, gridBoardPanel.Width, gridBoardPanel.Height, s).Plain(), "\n")

			assert.True(t, strings.HasPrefix(string([]rune(rows[10])[2:]), tt.title), "first title on %q", rows[10])
			assert.Contains(t, rows[len(rows)-1], tt.footer)
		})
	}
}

// TestDrawCardsTags covers each card's zone taking the tag the caller gives it, by the card's place
// in the listing, and the tile of a card's cover.
func TestDrawCardsTags(t *testing.T) {
	t.Parallel()

	s, _ := boardState(t)
	cv := gridCanvas(t, gridBoardPanel.Width, gridBoardPanel.Height, s)

	tags := map[any]bool{}
	for _, zone := range cv.Zones() {
		tags[zone.Tag] = true
	}

	for card := range 10 {
		assert.True(t, tags[cardZone{Index: card}], "card %d", card)
	}

	assert.True(t, tags[toggleZone{Grid: true}])
}
