// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package artwork

import (
	"image/color"
	"testing"

	"github.com/charmbracelet/x/ansi"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/internal/playback"
	"github.com/nicholas-fedor/gofi/internal/playback/queue"
	"github.com/nicholas-fedor/gofi/internal/tui/components/artwork/graphics"
	"github.com/nicholas-fedor/gofi/internal/tui/components/artwork/render"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/canvas"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/layout"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/style"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/theme"
)

// TestDrawTile covers drawing a tile:
//   - each cell is the upper half block, with its upper pixel's color in front and its lower
//     pixel's behind.
//   - the tile is cut to an area smaller than it.
//   - a nil tile leaves the cells as they were.
func TestDrawTile(t *testing.T) {
	t.Parallel()

	red, blue := color.RGBA{R: 0xFF, A: 0xFF}, color.RGBA{B: 0xFF, A: 0xFF}
	tile := cellTile([][]render.Cell{
		{{Top: red, Bottom: blue}, {Top: blue, Bottom: red}},
		{{Top: red, Bottom: red}, {Top: blue, Bottom: blue}},
	})
	under := canvas.Style{FG: nil, BG: ansi.BrightBlack}

	cv := canvas.New(4, 3, under)
	DrawTile(cv, &layout.Rect{Col: 1, Row: 1, Width: 1, Height: 2}, tile)

	assert.Equal(t, canvas.Style{FG: red, BG: blue}, cv.StyleAt(1, 1))
	assert.Equal(t, canvas.Style{FG: red, BG: red}, cv.StyleAt(1, 2))
	assert.Equal(t, render.HalfBlock, textAt(t, cv, 1, 1))
	assert.Equal(t, under, cv.StyleAt(2, 1), "the tile is cut to its area")
	assert.Equal(t, " ", textAt(t, cv, 2, 1))

	DrawTile(cv, &layout.Rect{Col: 0, Row: 0, Width: 4, Height: 3}, nil)
	assert.Equal(t, under, cv.StyleAt(0, 0), "a nil tile draws nothing")
}

// TestDrawPlaceholders covers a kitty graphics tile. Each cell draws its placeholder naming its
// row and column. The placeholders are in the image's ink over the background the cell had. The
// tile is cut to the area.
func TestDrawPlaceholders(t *testing.T) {
	t.Parallel()

	under := canvas.Style{FG: nil, BG: ansi.BrightBlack}
	tile := &Tile{ink: graphics.ID(0x123456), sixel: "", cells: nil, size: TileSize{Cols: 3, Rows: 2}, image: 0x123456}

	cv := canvas.New(5, 3, under)
	DrawTile(cv, &layout.Rect{Col: 1, Row: 1, Width: 2, Height: 5}, tile)

	assert.Equal(t, graphics.Placeholder(0, 0), textAt(t, cv, 1, 1))
	assert.Equal(t, graphics.Placeholder(1, 1), textAt(t, cv, 2, 2))
	assert.Equal(t, " ", textAt(t, cv, 3, 1), "cut to the area")
	assert.Equal(t, canvas.Style{FG: graphics.ID(0x123456), BG: ansi.BrightBlack}, cv.StyleAt(1, 1))
}

// TestPlaceSixelCut covers a sixel tile in an area too small for it: the placeholder stays and
// nothing is placed, since the image cannot be cut.
func TestPlaceSixelCut(t *testing.T) {
	t.Parallel()

	plain := canvas.Style{FG: nil, BG: nil, Bold: false, Italic: false, Underline: false}
	cv := canvas.New(10, 6, plain)
	tile := &Tile{ink: nil, sixel: "<s>", cells: nil, size: TileSize{Cols: 4, Rows: 2}, image: 0}

	DrawTile(cv, &layout.Rect{Col: 1, Row: 1, Width: 3, Height: 2}, tile)
	assert.Empty(t, cv.Pictures())
	assert.Equal(t, " ", textAt(t, cv, 1, 1))

	DrawTile(cv, &layout.Rect{Col: 1, Row: 1, Width: 4, Height: 2}, tile)
	assert.Len(t, cv.Pictures(), 1)
	assert.Equal(t, sixelBlank, textAt(t, cv, 4, 2))
}

// TestDrawCover covers a cover drawn over its placeholder:
//   - the area fills with the placeholder.
//   - the cover draws over it.
//   - a nil cover leaves the placeholder.
func TestDrawCover(t *testing.T) {
	t.Parallel()

	themes, err := theme.Builtin()
	require.NoError(t, err)

	pal := style.New(themes[0])
	red := color.RGBA{R: 0xFF, A: 0xFF}
	tile := cellTile([][]render.Cell{{{Top: red, Bottom: red}}})

	cv := canvas.New(4, 3, canvas.Style{FG: nil, BG: ansi.BrightBlack})
	DrawCover(cv, &layout.Rect{Col: 1, Row: 1, Width: 2, Height: 2}, tile, &pal)

	assert.Equal(t, canvas.Style{FG: red, BG: red}, cv.StyleAt(1, 1), "the cover draws over the placeholder")
	assert.Equal(t, pal.Art, cv.StyleAt(2, 2), "the placeholder fills the rest of the area")
	assert.Equal(t, canvas.Style{FG: nil, BG: ansi.BrightBlack}, cv.StyleAt(3, 1), "the area bounds the placeholder")

	DrawCover(cv, &layout.Rect{Col: 1, Row: 1, Width: 2, Height: 2}, nil, &pal)
	assert.Equal(t, pal.Art, cv.StyleAt(1, 1), "a nil cover leaves the placeholder")
}

// TestDrawIdle covers the note glyph the placeholder shows in its middle while no track is current,
// and the placeholder alone while a track's cover loads.
func TestDrawIdle(t *testing.T) {
	t.Parallel()

	themes, err := theme.Builtin()
	require.NoError(t, err)

	pal := style.New(themes[0])

	cv := canvas.New(5, 3, canvas.Style{})
	DrawNowPlaying(cv, &layout.Rect{Col: 0, Row: 0, Width: 5, Height: 3}, &playback.State{}, nil, &pal)

	assert.Equal(t, style.GlyphNote, textAt(t, cv, 2, 1))
	assert.Equal(t, pal.Style(theme.TextDim, theme.ArtPlaceholder, false), cv.StyleAt(2, 1))

	playing := &playback.State{Queue: []queue.Entry{{ID: 1}}, Current: 1}
	loading := canvas.New(5, 3, canvas.Style{})
	DrawNowPlaying(loading, &layout.Rect{Col: 0, Row: 0, Width: 5, Height: 3}, playing, nil, &pal)

	assert.Equal(t, " ", textAt(t, loading, 2, 1), "a current track shows no note")
	assert.Equal(t, pal.Art, loading.StyleAt(2, 1))
}
