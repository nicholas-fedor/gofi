// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package albums

import (
	"slices"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/internal/media"
	"github.com/nicholas-fedor/gofi/internal/ui/theme"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/artwork"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/canvas"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/designtest"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/layout"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/style"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/widget/grid"
)

// noFavorites marks no album as a favorite.
type noFavorites struct{}

// favoriteRefs marks the albums whose Refs it holds as favorites.
type favoriteRefs map[string]bool

// Album reports that no album is a favorite.
func (noFavorites) Album(*media.Album) bool { return false }

// Album reports whether the album's Ref is marked.
func (f favoriteRefs) Album(album *media.Album) bool { return f[album.Ref] }

// boardMenus returns the pickers the boards show in the Albums panel's top border: the source and
// the order. They are in the pickers' muted color, with their labels in a wide panel.
//
// Parameters:
//   - pal: the styles to draw with.
//   - source: the source picker's name.
//   - order: the sort picker's name.
//   - wide: whether the panel names its pickers.
//
// Returns:
//   - []style.Segment: the pickers.
func boardMenus(pal *style.Palette, source, order string, wide bool) []style.Segment {
	picker := pal.Style(theme.TextMuted, theme.Background, false)
	menus := []style.Segment{
		{Style: picker, Text: source + style.MenuArrow},
		{Style: picker, Text: style.Separator},
		{Style: picker, Text: order + style.MenuArrow},
	}

	if wide {
		label := pal.Style(theme.TextDim, theme.Background, false)

		menus = slices.Insert(menus, len(menus)-1, style.Segment{Style: label, Text: "sort "})
		menus = slices.Insert(menus, 0, style.Segment{Style: label, Text: "source "})
	}

	return menus
}

// boardLook returns what the Albums boards draw the panel with: no favorites, no covers, and the
// local files' pickers in recently added order.
//
// Parameters:
//   - pal: the styles to draw with.
//   - width: the width of the panel.
//
// Returns:
//   - Look: the look.
func boardLook(pal *style.Palette, width int) Look {
	return Look{
		Favorites: noFavorites{},
		Cover:     func(*media.Album) *artwork.Tile { return nil },
		Menus:     boardMenus(pal, "Local", "Recently added", layout.Wide(width)),
	}
}

// listCanvas draws the view's list into a canvas the size of a panel, with the panel at its top
// left.
func listCanvas(t *testing.T, s *State, width, height int, look *Look) *canvas.Canvas {
	t.Helper()

	pal := designtest.Palette(t)
	st := designtest.State()
	cv := canvas.New(width, height, pal.Base)

	Draw(cv, &layout.Rect{Col: 0, Row: 0, Width: width, Height: height}, &st, s, look, pal)

	return cv
}

// TestDrawMatchesBoard covers the list drawing the Albums panel of the 120x36 board and of the
// compact 80x24 board cell for cell:
//   - the title and count, the toolbar and the pickers.
//   - the columns the panel's width fits.
//   - the playing marker on Mezzanine and the cursor on Moon Safari.
//   - the range of the rows in view in the bottom border.
func TestDrawMatchesBoard(t *testing.T) {
	t.Parallel()

	pal := designtest.Palette(t)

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
			s.Resize(tt.rows, tt.panel.Width, tt.panel.Height)

			look := boardLook(pal, tt.panel.Width)
			got := listCanvas(t, s, tt.panel.Width, tt.panel.Height, &look).Plain()

			assert.Equal(t, strings.Join(designtest.Region(t, tt.board, &tt.panel), "\n"), got)
		})
	}
}

// TestDrawFavorites covers each favorite album taking the favorite's mark in its marker cell.
func TestDrawFavorites(t *testing.T) {
	t.Parallel()

	pal := designtest.Palette(t)
	s, _ := boardState(t)
	look := boardLook(pal, fullWidth)
	look.Favorites = favoriteRefs{"1": true}

	rows := strings.Split(listCanvas(t, s, fullWidth, fullHeight, &look).Plain(), "\n")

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

	pal := designtest.Palette(t)
	s, _ := boardState(t)
	look := boardLook(pal, 136)
	cv := listCanvas(t, s, 136, 43, &look)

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
	look := boardLook(pal, fullWidth)

	spec := func() style.Panel {
		cv := canvas.New(fullWidth, fullHeight, pal.Base)
		st := designtest.State()

		return Draw(cv, &layout.Rect{Col: 0, Row: 0, Width: fullWidth, Height: fullHeight}, &st, s, &look, pal)
	}()

	require.Len(t, spec.Toolbar, 2)
	assert.Equal(t, pal.Style(theme.AccentFg, theme.Accent, true), spec.Toolbar[1].Style, "the Grid button is active")
	assert.Equal(t, "1–10 of 1,046", spec.Footer)
}

// TestEnds covers the rows of the Albums view's listing that hold no album, which name the source
// while it loads.
func TestEnds(t *testing.T) {
	t.Parallel()

	s, _ := newState(t, &designtest.AlbumsBrowser{}, nil)

	assert.Equal(t, &grid.Ends{Last: nil, Loading: loadingCopy + "Local", Empty: emptyCopy}, s.ends())
	assert.Equal(t, &grid.Head{Title: Title, Menus: nil, CountCells: countCells, Grid: true}, headOf(&Look{}, true))
}
