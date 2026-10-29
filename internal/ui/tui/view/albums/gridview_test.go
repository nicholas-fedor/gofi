// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package albums

import (
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"

	"github.com/nicholas-fedor/gofi/internal/media"
	"github.com/nicholas-fedor/gofi/internal/ui/theme"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/canvas"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/designtest"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/layout"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/paging"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/style"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/widget/list"
)

// gridBoard is the frame of the 120x36 grid board.
const gridBoard = "albums-grid-120x36.txt"

// gridBoardPanel is where the main panel sits on the 120x36 grid board, as on every board of
// the full layout.
var gridBoardPanel = layout.Rect{Col: 24, Row: 1, Width: fullWidth, Height: fullHeight}

// gridCanvas draws the view's grid into a canvas the size of the panel, with the panel at its top
// left and the board's pickers in its top border.
//
// Parameters:
//   - t: the test.
//   - width: the width of the panel.
//   - height: the height of the panel.
//   - s: the view, whose grid shows.
//
// Returns:
//   - *canvas.Canvas: the canvas.
func gridCanvas(t *testing.T, width, height int, s *State) *canvas.Canvas {
	t.Helper()

	pal := designtest.Palette(t)
	st := designtest.State()
	cv := canvas.New(width, height, pal.Base)

	showGrid(s, width, height)
	look := boardLook(pal, width)
	Draw(cv, &layout.Rect{Col: 0, Row: 0, Width: width, Height: height}, &st, s, &look, pal)

	return cv
}

// cardRowHeight is the height of a card with its outline, from the 120x36 grid board.
const cardRowHeight = 13

// showGrid shows the view's grid fitted to a panel, as a resize and the grid toggle do.
//
// Parameters:
//   - s: the view.
//   - width: the width of the panel, including its border.
//   - height: the height of the panel, including its border.
func showGrid(s *State, width, height int) {
	s.grid.Fit(width, height)

	if !s.grid.On() {
		s.grid.Toggle(s.albums)
	}
}

// scrollGrid scrolls the grid of a panel so its first visible card row is top. It keeps the
// cursor where it is, as moving the cursor down past the cards in view and back does.
//
// Parameters:
//   - s: the view.
//   - width: the width of the panel, including its border.
//   - height: the height of the panel, including its border.
//   - top: the first visible card row.
func scrollGrid(s *State, width, height, top int) {
	showGrid(s, width, height)

	cursor := s.albums.Cursor()
	cols, rows := s.grid.Size()

	s.grid.Point(s.albums, (top+rows-1)*cols)
	s.albums.Point(cursor)
}

// smallState returns the Albums view of the local files with albums, the cursor and nothing else.
//
// Parameters:
//   - t: the test.
//   - albums: the albums.
//   - cursor: the cursor.
//
// Returns:
//   - *State: the view.
func smallState(t *testing.T, albums *list.List[media.Album], cursor int) *State {
	t.Helper()

	s, _ := newState(t, &designtest.AlbumsBrowser{}, nil)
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
//   - the muted artist, the dim year and the art placeholder.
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

// TestDrawAlbumGridStates covers the cards no board shows, in a panel of three cards:
//   - albums still loading show the art placeholder and a dim ellipsis.
//   - the slots past the end stay blank.
//   - the loading and failure notes take the place of the first card that did not load.
func TestDrawAlbumGridStates(t *testing.T) {
	t.Parallel()

	albums := designtest.BoardAlbums()

	// pending has its first page loaded and two albums of its second page still loading.
	pending := listOf(pagerOf(albums, paging.DefaultPageSize+4))
	landAll(t, pending, pending.Load(t.Context(), testGen))
	pending.Point(paging.DefaultPageSize + 2)
	_ = pending.LoadAround(t.Context(), testGen, 1)

	loading := listOf(pagerOf(albums, designtest.AlbumsCount))
	_ = loading.Load(t.Context(), testGen)

	// failed has its first page loaded and its second page failed.
	failed := listOf(pagerOf(albums, media.TotalUnknown, 1))
	landAll(t, failed, failed.Load(t.Context(), testGen))
	failed.Point(paging.DefaultPageSize - 1)
	landAll(t, failed, failed.LoadAround(t.Context(), testGen, 1))

	// tests list a listing and a cursor with cells of the panel's rows.
	tests := []struct {
		// name names the case.
		name string
		// albums is the listing.
		albums *list.List[media.Album]
		// want maps a panel row to the cells expected from a column on.
		want map[int]map[int]string
		// cursor is the album under the cursor.
		cursor int
	}{
		{"loading albums", pending, map[int]map[int]string{
			10: {2: style.GlyphPending + "   ", 21: style.GlyphPending + "   ", 40: strings.Repeat(" ", 18)},
			14: {43: "103–104 of 104"},
		}, paging.DefaultPageSize + 2},
		{"first page loading", loading, map[int]map[int]string{
			1:  {2: style.GlyphLoading + loadingCopy + "Local" + style.GlyphPending},
			10: {2: strings.Repeat(" ", 56)},
		}, 0},
		{"page failed", failed, map[int]map[int]string{
			1: {21: "× load failed · ctrl+r"},
		}, paging.DefaultPageSize - 1},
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

// TestDrawAlbumGridNoteCut covers a failure note wider than the panel, in a panel one card wide
// and two cards tall. The note takes the place of the first album that did not load, under the
// last one that did. It is cut at the panel's inside, so the border stays whole. The cut falls
// within a part of the note or where one ends.
func TestDrawAlbumGridNoteCut(t *testing.T) {
	t.Parallel()

	// height fits two cards down, 13 rows tall.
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
		{"within a part", "× load failed · c", 20},
		{"where a part ends", "× load failed", 16},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			failed := listOf(pagerOf(designtest.BoardAlbums(), media.TotalUnknown, 1))
			landAll(t, failed, failed.Load(t.Context(), testGen))
			failed.Point(paging.DefaultPageSize - 1)
			landAll(t, failed, failed.LoadAround(t.Context(), testGen, 1))

			s := smallState(t, failed, paging.DefaultPageSize-1)
			scrollGrid(s, tt.width, height, paging.DefaultPageSize-1)
			rows := strings.Split(gridCanvas(t, tt.width, height, s).Plain(), "\n")
			row := []rune(rows[1+cardRowHeight])

			assert.Equal(t, tt.note, string(row[2:tt.width-1]), "the note is cut at the panel's inside")
			assert.Equal(t, style.EdgeVertical, string(row[tt.width-1]), "the border stays whole")
		})
	}
}

// TestDrawAlbumGridPlayingCursor covers the playing album under the cursor: the outline and the
// accent title mark the cursor, and the marker keeps the playing color.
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
			scrollGrid(s, gridBoardPanel.Width, gridBoardPanel.Height, tt.top)
			rows := strings.Split(gridCanvas(t, gridBoardPanel.Width, gridBoardPanel.Height, s).Plain(), "\n")

			assert.True(t, strings.HasPrefix(string([]rune(rows[10])[2:]), tt.title), "first title on %q", rows[10])
			assert.Contains(t, rows[len(rows)-1], tt.footer)
		})
	}
}

// TestDrawCardsTags covers each card's zone taking the tag the caller gives it, by the card's
// place in the listing. It also covers the tile of a card's cover.
func TestDrawCardsTags(t *testing.T) {
	t.Parallel()

	s, _ := boardState(t)
	cv := gridCanvas(t, gridBoardPanel.Width, gridBoardPanel.Height, s)

	tags := map[any]bool{}
	for _, zone := range cv.Zones() {
		tags[zone.Tag] = true
	}

	for card := range 10 {
		assert.True(t, tags[CardZone{Index: card}], "card %d", card)
	}

	assert.True(t, tags[ToggleZone{Grid: true}])
}
