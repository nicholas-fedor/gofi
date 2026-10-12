// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package tui

import (
	"image/color"

	"github.com/nicholas-fedor/gofi/internal/ui/tui/art"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/graphics"
)

// artTile is a cover drawn into a tile: its half-block cells row by row, a kitty graphics image
// its placeholders show, or a sixel image drawn over its cells. A nil *artTile is an album
// without a cover, whose tile keeps the art placeholder.
type artTile struct {
	// ink is the foreground color the placeholders name the image by, or nil for cells.
	ink color.Color
	// sixel is the sixel image, or "" for cells and kitty graphics.
	sixel string
	// cells are the cover's half-block cells row by row, or nil for an image.
	cells [][]art.Cell
	// size is the tile's size, which an image's placeholders fill.
	size tileSize
	// image is the kitty graphics image the placeholders show, or 0 for cells.
	image graphics.ID
}

// tileSize is the size of a cover tile in cells. Each cell stacks two pixels, so a tile twice as
// wide as it is tall is square.
type tileSize struct {
	// cols is the width in cells.
	cols int
	// rows is the height in cells.
	rows int
}

// tileKey names one cover tile: an album of a source, drawn at a size, in a color depth and a
// protocol, over a panel's color.
type tileKey struct {
	// source is the key of the album's source, such as "local" or "navidrome:3".
	source string
	// album is the album's Ref in its source.
	album string
	// size is the tile's size.
	size tileSize
	// profile is the color depth the tile is drawn in.
	profile art.Profile
	// bg is the color of the panel behind the tile, which transparent pixels show.
	bg color.RGBA
	// protocol is how the terminal draws the tile.
	protocol graphics.Protocol
	// cell is the size of a cell in pixels for a kitty graphics or sixel image, which sets its
	// pixels, and the zero size for cells.
	cell graphics.Size
}

// tileMemo keeps the cover tiles drawn most recently, up to a bound, and drops the one used least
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
	tile *artTile
	// used is the clock reading of the tile's last use.
	used uint64
}

// memoTiles is how many cover tiles the memo keeps at least: a few screens of album cards.
const memoTiles = 64

// newTileMemo returns an empty memo that keeps memoTiles tiles.
//
// Returns:
//   - *tileMemo: the memo.
func newTileMemo() *tileMemo {
	return &tileMemo{entries: map[tileKey]memoEntry{}, clock: 0, dropped: nil, limit: memoTiles}
}

// bound sets how many tiles the memo keeps: memoTiles, or every tile the screen shows when it
// shows more, so the tiles on screen never push one another out. A lower bound drops the tiles
// used least recently at once.
//
// Parameters:
//   - shown: how many tiles the screen shows.
func (m *tileMemo) bound(shown int) {
	m.limit = max(memoTiles, shown)
	m.trim()
}

// count returns how many tiles the memo holds.
//
// Returns:
//   - int: the count.
func (m *tileMemo) count() int {
	return len(m.entries)
}

// drain returns the images of the tiles the memo dropped since the last drain, which the
// terminal can delete.
//
// Returns:
//   - []graphics.ID: the images, or nil.
func (m *tileMemo) drain() []graphics.ID {
	dropped := m.dropped

	m.dropped = nil

	return dropped
}

// drop notes the image of a tile the memo no longer keeps.
//
// Parameters:
//   - tile: the tile, or nil.
func (m *tileMemo) drop(tile *artTile) {
	if tile != nil && tile.image != 0 {
		m.dropped = append(m.dropped, tile.image)
	}
}

// get returns a tile, leaving the order of use as it is, so drawing changes nothing.
//
// Parameters:
//   - key: the tile's key.
//
// Returns:
//   - *artTile: the tile, or nil for an album without a cover.
//   - bool: whether the memo holds the tile.
func (m *tileMemo) get(key tileKey) (*artTile, bool) {
	entry, ok := m.entries[key]

	return entry.tile, ok
}

// put keeps a tile as the one used most recently, replacing any tile under its key, and drops
// the tile used least recently when the memo holds more than its bound.
//
// Parameters:
//   - key: the tile's key.
//   - tile: the tile, or nil for an album without a cover.
func (m *tileMemo) put(key tileKey, tile *artTile) {
	m.clock++

	if old, ok := m.entries[key]; ok {
		m.drop(old.tile)
	}

	m.entries[key] = memoEntry{tile: tile, used: m.clock}
	m.trim()
}

// touch marks a tile as just used, so the memo drops it last.
//
// Parameters:
//   - key: the tile's key.
//
// Returns:
//   - bool: whether the memo holds the tile.
func (m *tileMemo) touch(key tileKey) bool {
	entry, ok := m.entries[key]
	if ok {
		m.clock++

		entry.used = m.clock
		m.entries[key] = entry
	}

	return ok
}

// trim drops the tiles used least recently until the memo holds no more than its bound.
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
