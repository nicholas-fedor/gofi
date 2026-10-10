// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package tui

import (
	"image/color"

	"github.com/nicholas-fedor/gofi/internal/ui/tui/art"
)

// artTile is a cover drawn into a tile: its cells row by row, or nil for an album without a
// cover, whose tile keeps the art placeholder.
type artTile [][]art.Cell

// tileSize is the size of a cover tile in cells. Each cell stacks two pixels, so a tile twice as
// wide as it is tall is square.
type tileSize struct {
	// cols is the width in cells.
	cols int
	// rows is the height in cells.
	rows int
}

// tileKey names one cover tile: an album of a source, drawn at a size, in a color depth, over a
// panel's color.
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
}

// tileMemo keeps the cover tiles drawn most recently, up to a bound, and drops the one used least
// recently to make room for another. The bound is small, so finding that tile scans them all.
type tileMemo struct {
	// entries holds the tiles by key.
	entries map[tileKey]memoEntry
	// clock counts the uses of tiles, to order them.
	clock uint64
	// limit is the most tiles the memo keeps.
	limit int
}

// memoEntry is one tile the memo keeps.
type memoEntry struct {
	// tile is the drawn cover, or nil for an album without one.
	tile artTile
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
	return &tileMemo{entries: map[tileKey]memoEntry{}, clock: 0, limit: memoTiles}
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

// get returns a tile, leaving the order of use as it is, so drawing changes nothing.
//
// Parameters:
//   - key: the tile's key.
//
// Returns:
//   - artTile: the tile, or nil for an album without a cover.
//   - bool: whether the memo holds the tile.
func (m *tileMemo) get(key tileKey) (artTile, bool) {
	entry, ok := m.entries[key]

	return entry.tile, ok
}

// put keeps a tile as the one used most recently, replacing any tile under its key, and drops
// the tile used least recently when the memo holds more than its bound.
//
// Parameters:
//   - key: the tile's key.
//   - tile: the tile, or nil for an album without a cover.
func (m *tileMemo) put(key tileKey, tile artTile) {
	m.clock++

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

		delete(m.entries, oldest)
	}
}
