// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package artwork

import (
	"image/color"
	"strconv"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/internal/source"
	"github.com/nicholas-fedor/gofi/internal/tui/components/artwork/graphics"
	"github.com/nicholas-fedor/gofi/internal/tui/components/artwork/render"
)

// memoKey returns the key of the player's tile of the numbered album.
//
// Parameters:
//   - n: the album's number.
//
// Returns:
//   - tileKey: the key.
func memoKey(n int) tileKey {
	return tileKey{
		from: source.Origin{Key: source.LocalKey}, album: "album " + strconv.Itoa(n), size: playerSize, profile: render.TrueColor,
		bg: color.RGBA{R: 0x1A, G: 0x1B, B: 0x26, A: 0xFF}, protocol: graphics.Blocks,
		cell: graphics.Size{Width: 0, Height: 0},
	}
}

// oneCell returns a tile of one cell in one color.
//
// Parameters:
//   - c: the color.
//
// Returns:
//   - *Tile: the tile.
func oneCell(c color.RGBA) *Tile {
	return cellTile([][]render.Cell{{{Top: c, Bottom: c}}})
}

// TestTileMemo covers keeping tiles:
//   - a tile comes back as it was put.
//   - a tile put again replaces it.
//   - an album without a cover is kept as a nil tile.
//   - an unknown key is not held.
func TestTileMemo(t *testing.T) {
	t.Parallel()

	memo := newTileMemo()
	red, blue := color.RGBA{R: 0xFF, A: 0xFF}, color.RGBA{B: 0xFF, A: 0xFF}

	memo.put(memoKey(1), oneCell(red))
	memo.put(memoKey(2), nil)

	tile, ok := memo.get(memoKey(1))
	require.True(t, ok)
	assert.Equal(t, oneCell(red), tile)

	tile, ok = memo.get(memoKey(2))
	require.True(t, ok, "an album without a cover is remembered")
	assert.Nil(t, tile)

	_, ok = memo.get(memoKey(3))
	assert.False(t, ok)
	assert.False(t, memo.touch(memoKey(3)))

	memo.put(memoKey(1), oneCell(blue))

	tile, _ = memo.get(memoKey(1))
	assert.Equal(t, oneCell(blue), tile, "a tile put again replaces the old one")
	assert.Equal(t, 2, memo.count())
}

// TestTileMemoBound covers the memo's bound:
//   - the memo keeps 64 tiles and drops the one used least recently.
//   - touching a tile makes another one the least recently used, and getting it does not.
//   - the memo keeps every tile on screen when the screen shows more, until the screen shows fewer
//     again.
func TestTileMemoBound(t *testing.T) {
	t.Parallel()

	memo := newTileMemo()

	for n := range memoTiles {
		memo.put(memoKey(n), nil)
	}

	memo.touch(memoKey(0))
	memo.get(memoKey(1))
	memo.put(memoKey(memoTiles), nil)

	assert.Equal(t, memoTiles, memo.count())
	assert.True(t, memo.touch(memoKey(0)), "a touched tile stays")
	assert.False(t, memo.touch(memoKey(1)), "the tile used least recently goes, however often it is drawn")
	assert.True(t, memo.touch(memoKey(memoTiles)))

	shown := memoTiles + memoTiles/2
	memo.bound(shown)

	for n := range shown {
		memo.put(memoKey(1000+n), nil)
	}

	assert.Equal(t, shown, memo.count(), "every tile on screen stays")

	memo.bound(0)
	assert.Equal(t, memoTiles, memo.count(), "a smaller screen lets the memo shrink back")

	for n := range memoTiles {
		assert.True(t, memo.touch(memoKey(1000+shown-memoTiles+n)), "the tiles used most recently stay")
	}
}

// TestTileMemoDrain covers the images of the tiles the memo drops. The images of one replaced
// under its key and of one dropped for room come out of drain once. Tiles of cells or without a
// cover give none.
func TestTileMemoDrain(t *testing.T) {
	t.Parallel()

	memo := newTileMemo()
	image := func(id graphics.ID) *Tile {
		return &Tile{ink: id, cells: nil, size: playerSize, image: id}
	}

	memo.put(memoKey(1), image(7))
	memo.put(memoKey(1), image(8))
	memo.put(memoKey(2), oneCell(color.RGBA{R: 0xFF, A: 0xFF}))
	memo.put(memoKey(3), nil)

	assert.Equal(t, []graphics.ID{7}, memo.drain(), "the replaced image")
	assert.Empty(t, memo.drain())

	memo.limit = 0
	memo.trim()
	assert.Equal(t, []graphics.ID{8}, memo.drain(), "the image dropped for room")
}

// count returns how many tiles the memo holds.
//
// Returns:
//   - int: the count.
func (m *tileMemo) count() int {
	return len(m.entries)
}
