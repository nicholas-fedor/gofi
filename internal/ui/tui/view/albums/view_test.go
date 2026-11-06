// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package albums

import (
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"

	"github.com/nicholas-fedor/gofi/internal/media"
	"github.com/nicholas-fedor/gofi/internal/playback"
	"github.com/nicholas-fedor/gofi/internal/ui/theme"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/canvas"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/designtest"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/layout"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/style"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/view"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/widget/grid"
)

// favoriteRefs marks the albums and the tracks whose Refs it holds as favorites.
type favoriteRefs map[string]bool

// The fake serves the view's marks.
var _ view.Marks = favoriteRefs{}

// Album reports whether the album's Ref is a favorite.
func (f favoriteRefs) Album(album *media.Album) bool { return f[album.Ref] }

// Artist reports that no artist is a favorite.
func (favoriteRefs) Artist(*media.Artist) bool { return false }

// Track reports whether the track's Ref is a favorite.
func (f favoriteRefs) Track(track *media.Track) bool { return f[track.Ref] }

// Queued reports that no queue entry is a favorite.
func (favoriteRefs) Queued(*playback.Item) bool { return false }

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
func listCanvas(t *testing.T, s *State, width, height int) *canvas.Canvas {
	t.Helper()

	return drawPanel(t, s, width, height, noMarks{})
}

// TestDrawMatchesBoard covers the list drawing the Albums panel of the 120x36 board and of the
// compact 80x24 board cell for cell:
//   - the title and count, the toolbar and the pickers.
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

	assert.True(t, tags[RowZone{Index: 0}])
	assert.True(t, tags[ToggleZone{Grid: false}])
	assert.True(t, tags[ToggleZone{Grid: true}])

	for _, order := range []media.AlbumSort{media.SortName, media.SortArtist, media.SortYear, media.SortAdded} {
		assert.True(t, tags[ColumnZone{Order: order}], order.String())
	}

	assert.False(t, tags[ColumnZone{Order: media.SortPlays}], "the local files offer no play counts")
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

// TestEnds covers the rows of the Albums view's listing that hold no album, which name the source
// while it loads.
func TestEnds(t *testing.T) {
	t.Parallel()

	s, _ := newState(t, &designtest.AlbumsBrowser{}, nil)

	assert.Equal(t, &grid.Ends{Last: nil, Loading: loadingCopy + "Local", Empty: emptyCopy}, s.ends())
	assert.Equal(t, &grid.Head{Title: Title, Menus: nil, CountCells: countCells, Grid: true}, headOf(&look{favorites: nil, cover: nil, menus: nil}, true))
}
