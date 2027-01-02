// Copyright (c) Nicholas Fedor 2027 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package artwork

import (
	"image"
	"unicode/utf8"

	tea "charm.land/bubbletea/v2"

	"github.com/nicholas-fedor/gofi/internal/source"
	"github.com/nicholas-fedor/gofi/internal/tui/components/artwork/graphics"
	"github.com/nicholas-fedor/gofi/internal/tui/components/artwork/icon"
	"github.com/nicholas-fedor/gofi/internal/tui/components/artwork/render"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/canvas"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/layout"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/style"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/theme"
)

// noteBitmap is the note in pixels of half a cell, for a tile without a picture of it.
type noteBitmap struct {
	// lines are the rows of pixels, where # is ink.
	lines []string
	// tile is the smallest tile the bitmap is drawn for. A tile twice as large doubles its pixels.
	tile TileSize
}

const (
	// loadingText shows in a tile whose cover has not loaded yet.
	loadingText = "loading…"
	// lowerHalf is a cell whose lower pixel alone is ink.
	lowerHalf = "▄"
	// bothHalves is a cell of two pixels of ink.
	bothHalves = "█"
	// notePixel marks a pixel of ink in a noteBitmap.
	notePixel = '#'
	// cellPixels is how many pixels a cell stacks.
	cellPixels = 2
)

// noteBitmaps are the note's bitmaps, largest first.
//
//nolint:mnd // The sizes are the tiles of the album grid and the full player.
var noteBitmaps = []noteBitmap{
	{tile: TileSize{Cols: 16, Rows: 8}, lines: []string{
		"....#...",
		"....##..",
		"....###.",
		"....#.##",
		"....#..#",
		"....#..#",
		"....#...",
		".####...",
		"#####...",
		".###....",
	}},
	{tile: TileSize{Cols: 8, Rows: 4}, lines: []string{
		"..#..",
		"..##.",
		"..#.#",
		"..#.#",
		"###..",
		"##...",
	}},
}

// ink reports whether a pixel of the bitmap, drawn at a scale, is ink.
//
// Parameters:
//   - col: the pixel's column from the left edge of the bitmap.
//   - row: the pixel's row from the top edge of the bitmap.
//   - scale: how many pixels wide and tall each pixel of the bitmap is drawn.
//
// Returns:
//   - bool: whether it is, false outside the bitmap.
func (n *noteBitmap) ink(col, row, scale int) bool {
	if col < 0 || row < 0 || row/scale >= len(n.lines) {
		return false
	}

	line := n.lines[row/scale]

	return col/scale < len(line) && line[col/scale] == notePixel
}

// note returns the note for a tile without a cover.
//
// It is the note's picture in a terminal that draws pictures, and half blocks elsewhere or when the
// picture could not be drawn. Until the picture is drawn, an album's tile says that it is loading
// and a tile without an album is blank.
//
// Parameters:
//   - key: the tile.
//
// Returns:
//   - *Tile: the tile.
func (a *Artwork) note(key *tileKey) *Tile {
	note, pictured := a.noteKey(key)
	if !pictured {
		return marked(markNote)
	}

	if tile, _ := a.memo.get(note); tile != nil {
		return tile
	}

	if _, failed := a.waits[coverAlbum{from: note.from, album: note.album}]; failed {
		return marked(markNote)
	}

	if key.album == "" {
		return marked(markBlank)
	}

	return marked(markLoading)
}

// noteKey returns the key of the note's picture at a tile's size, which every tile of that size
// without a cover shows.
//
// Parameters:
//   - key: the tile.
//
// Returns:
//   - tileKey: the picture's key, whose album is empty.
//   - bool: false when the terminal draws no pictures or the theme leaves the note's colors to the
//     terminal.
func (a *Artwork) noteKey(key *tileKey) (tileKey, bool) {
	if !key.protocol.Pixels() || a.theme == nil {
		return tileKey{}, false
	}

	ink, fixedInk := a.theme.RGB(theme.TextDim)
	bg, fixedBg := a.theme.RGB(theme.ArtPlaceholder)

	note := *key

	note.from, note.album, note.ink, note.bg = source.Origin{}, "", ink, bg

	return note, fixedInk && fixedBg
}

// requestNote starts drawing the note's picture, unless it is drawn or being drawn.
//
// Parameters:
//   - note: the picture's key, from noteKey.
//
// Returns:
//   - tea.Cmd: the command, or nil.
func (a *Artwork) requestNote(note *tileKey) tea.Cmd {
	if _, ok := a.pending[*note]; ok || a.memo.touch(*note) || a.waiting(*note) {
		return nil
	}

	return a.load(*note, nil, image.Point{})
}

// paintNote draws the note's picture.
//
// Parameters:
//   - key: the picture's key, from noteKey.
//   - id: the image ID, for kitty graphics.
//   - term: where gofi runs.
//
// Returns:
//   - *Tile: the picture.
//   - string: the kitty graphics upload, or "".
//   - error: the encoding failure.
func paintNote(key *tileKey, id graphics.ID, term graphics.Terminal) (*Tile, string, error) {
	size := key.picture()

	return paintCover(icon.Draw(icon.Note, size.X, size.Y, key.ink, key.bg), key, id, term)
}

// drawLoading writes "loading…" in the middle of a tile, or nothing in a tile narrower than that.
//
// Parameters:
//   - cv: the canvas to draw on.
//   - area: the tile.
//   - pal: the styles to draw with.
func drawLoading(cv *canvas.Canvas, area *layout.Rect, pal *style.Palette) {
	width := utf8.RuneCountInString(loadingText)
	if area.Width < width {
		return
	}

	cv.Text(area.Col+(area.Width-width)/layout.Halves, area.Row+(area.Height-1)/layout.Halves, loadingText,
		pal.Style(theme.TextDim, theme.ArtPlaceholder, false), width)
}

// drawNote draws the note in half-block cells in the middle of a tile, or nothing in a tile smaller
// than 8 by 4 cells.
//
// Parameters:
//   - cv: the canvas to draw on.
//   - area: the tile.
//   - pal: the styles to draw with.
func drawNote(cv *canvas.Canvas, area *layout.Rect, pal *style.Palette) {
	ink := pal.Style(theme.TextDim, theme.ArtPlaceholder, false)

	for i := range noteBitmaps {
		bitmap := &noteBitmaps[i]

		scale := min(area.Width/bitmap.tile.Cols, area.Height/bitmap.tile.Rows)
		if scale == 0 {
			continue
		}

		left := (area.Width - scale*len(bitmap.lines[0])) / layout.Halves
		top := (area.Height*cellPixels - scale*len(bitmap.lines)) / layout.Halves

		for row := range area.Height {
			for col := range area.Width {
				upper := bitmap.ink(col-left, row*cellPixels-top, scale)
				lower := bitmap.ink(col-left, row*cellPixels+1-top, scale)

				if glyph := halfBlocks(upper, lower); glyph != "" {
					cv.Text(area.Col+col, area.Row+row, glyph, ink, 1)
				}
			}
		}

		return
	}
}

// halfBlocks returns the character that draws a cell's two pixels.
//
// Parameters:
//   - upper: whether the upper pixel is ink.
//   - lower: whether the lower pixel is ink.
//
// Returns:
//   - string: the character, or "" when neither is.
func halfBlocks(upper, lower bool) string {
	switch {
	case upper && lower:
		return bothHalves
	case upper:
		return render.HalfBlock
	case lower:
		return lowerHalf
	default:
		return ""
	}
}
