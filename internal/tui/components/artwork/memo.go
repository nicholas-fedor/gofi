// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package artwork

import (
	"image"
	"image/color"

	"github.com/nicholas-fedor/gofi/internal/source"
	"github.com/nicholas-fedor/gofi/internal/tui/components/artwork/graphics"
	"github.com/nicholas-fedor/gofi/internal/tui/components/artwork/paint"
	"github.com/nicholas-fedor/gofi/internal/tui/components/artwork/render"
)

// Tile is what an art tile shows over the art placeholder.
//
// For a cover, it holds the tile's half-block cells row by row, or a kitty graphics image its
// placeholders show. Otherwise it holds a sixel or iTerm2 image painted over its cells. A tile
// without a picture has a mark, and a nil *Tile shows the art placeholder alone.
type Tile struct {
	// ink is the foreground color by which the placeholders identify the image, or nil for cells.
	ink color.Color
	// painted is the sequence of a sixel or iTerm2 image, or "" for cells and kitty graphics.
	painted string
	// cells are the cover's half-block cells row by row, or nil for an image.
	cells [][]render.Cell
	// size is the tile's size, which an image's placeholders fill.
	size TileSize
	// mark is what the tile shows in place of a picture, or 0 for a picture.
	mark tileMark
	// image is the kitty graphics image the placeholders show, or 0 for cells.
	image graphics.ID
}

// tileMark is what a tile without a picture shows.
type tileMark int

// TileSize is the size of a cover tile in cells. Each cell stacks two pixels, so a tile twice as
// wide as it is tall is square.
type TileSize struct {
	// Cols is the width in cells.
	Cols int
	// Rows is the height in cells.
	Rows int
}

// tileKey identifies one cover tile by its album and source, its size, the panel's color behind
// it, and the color depth and protocol it is drawn in.
type tileKey struct {
	// album is the album's Ref in its source, or "" for the note.
	album string
	// from is the origin of the album's source, or the zero origin for the note.
	from source.Origin
	// size is the tile's size.
	size TileSize
	// cell is the size of a cell in pixels for a tile drawn as a picture, which sets how many
	// pixels the picture has, or the zero size for cells.
	cell graphics.Size
	// profile is the color depth the tile is drawn in.
	profile render.Profile
	// protocol is how the terminal draws the tile.
	protocol graphics.Protocol
	// bg is the color of the panel behind the tile, which transparent pixels show.
	bg color.RGBA
	// ink is the color of the note, or the zero color for a cover.
	ink color.RGBA
}

// tileMemo keeps the cover tiles drawn most recently, up to a bound. It drops the one used least
// recently to make room for another. The bound is small, so finding that tile scans them all.
type tileMemo struct {
	// entries holds the tiles by key.
	entries map[tileKey]memoEntry
	// dropped holds the images of the tiles the memo dropped since they were last drained.
	dropped []graphics.ID
	// clock counts the uses of tiles, to order them.
	clock uint64
	// limit is the most tiles the memo keeps.
	limit int
}

// memoEntry is one tile the memo keeps.
type memoEntry struct {
	// tile is the drawn cover, or nil for an album without one.
	tile *Tile
	// used is the clock reading of the tile's last use.
	used uint64
}

// The marks.
const (
	// markLoading says that the album's cover is still loading.
	markLoading tileMark = iota + 1
	// markNote is the note in half blocks, for a tile without a cover.
	markNote
	// markBlank is nothing, for a tile without an album until the note's picture is drawn.
	markBlank
)

// memoTiles is how many cover tiles the memo keeps at least, a few screens of album cards.
const memoTiles = 64

// A tile is the tag of the image it places, which the painter paints.
var _ paint.Image = (*Tile)(nil)

// Sequence returns the tile's sixel or iTerm2 image, for the painter to draw over its cells.
//
// Returns:
//   - string: the sequence, or "" for cells and kitty graphics.
func (t *Tile) Sequence() string {
	return t.painted
}

// picture returns the tile's size in the terminal's pixels, which is the size its cover is drawn
// at.
//
// Returns:
//   - [image.Point]: the size, or the zero point for a tile of cells, which is drawn from the whole
//     cover.
func (k *tileKey) picture() image.Point {
	return image.Pt(k.size.Cols*k.cell.Width, k.size.Rows*k.cell.Height)
}

// newTileMemo returns an empty memo that keeps 64 tiles.
//
// Returns:
//   - *tileMemo: the memo.
func newTileMemo() *tileMemo {
	return &tileMemo{entries: map[tileKey]memoEntry{}, clock: 0, dropped: nil, limit: memoTiles}
}

// bound sets how many tiles the memo keeps.
//
// It keeps 64 tiles, or every tile the screen shows when there are more, which stops the tiles on
// screen from pushing one another out. A lower bound drops the tiles used least recently at once.
//
// Parameters:
//   - shown: how many tiles the screen shows.
func (m *tileMemo) bound(shown int) {
	m.limit = max(memoTiles, shown)
	m.trim()
}

// drain returns the images of the tiles the memo dropped since the last drain, which the terminal
// can delete.
//
// Returns:
//   - []graphics.ID: the images, or nil.
func (m *tileMemo) drain() []graphics.ID {
	dropped := m.dropped

	m.dropped = nil

	return dropped
}

// drop notes the image of a tile the memo has let go.
//
// Parameters:
//   - tile: the tile, or nil.
func (m *tileMemo) drop(tile *Tile) {
	if tile != nil && tile.image != 0 {
		m.dropped = append(m.dropped, tile.image)
	}
}

// get returns a tile and leaves the order of use as it is, so drawing changes nothing.
//
// Parameters:
//   - key: the tile's key.
//
// Returns:
//   - *Tile: the tile, or nil for an album without a cover.
//   - bool: whether the memo has the tile.
func (m *tileMemo) get(key tileKey) (*Tile, bool) {
	entry, ok := m.entries[key]

	return entry.tile, ok
}

// put keeps a tile as the one used most recently, replacing any tile under its key. It drops the
// tile used least recently when the memo has more tiles than its bound.
//
// Parameters:
//   - key: the tile's key.
//   - tile: the tile, or nil for an album without a cover.
func (m *tileMemo) put(key tileKey, tile *Tile) {
	m.clock++

	if old, ok := m.entries[key]; ok {
		m.drop(old.tile)
	}

	m.entries[key] = memoEntry{tile: tile, used: m.clock}
	m.trim()
}

// touch marks a tile as the one used most recently, which makes the memo drop it last.
//
// Parameters:
//   - key: the tile's key.
//
// Returns:
//   - bool: whether the memo has the tile.
func (m *tileMemo) touch(key tileKey) bool {
	entry, ok := m.entries[key]
	if ok {
		m.clock++

		entry.used = m.clock
		m.entries[key] = entry
	}

	return ok
}

// trim drops the tiles used least recently until the memo has no more tiles than its bound.
func (m *tileMemo) trim() {
	for len(m.entries) > m.limit {
		var (
			oldest tileKey
			least  uint64
			found  bool
		)

		for key, entry := range m.entries {
			if !found || entry.used < least {
				oldest, least, found = key, entry.used, true
			}
		}

		m.drop(m.entries[oldest].tile)
		delete(m.entries, oldest)
	}
}
