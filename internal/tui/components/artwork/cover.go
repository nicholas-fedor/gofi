// Copyright (c) Nicholas Fedor 2027 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package artwork

import (
	"image/color"

	"github.com/nicholas-fedor/gofi/internal/playback"
	"github.com/nicholas-fedor/gofi/internal/source"
	"github.com/nicholas-fedor/gofi/internal/tui/components/artwork/graphics"
)

// Cover returns what an album's tile shows, for drawing, and changes nothing.
//
// It is the album's cover once drawn, and until then the tile says that the cover is loading. An
// album without a cover shows the note, and so does one whose cover could not be loaded.
//
// Parameters:
//   - sourceKey: the key of the album's source.
//   - album: the album's Ref, or "" when unknown.
//   - size: the tile's size.
//   - bg: the color of the panel behind the tile.
//
// Returns:
//   - *Tile: the tile, or nil where no cover is ever drawn, such as for a nil Artwork.
func (a *Artwork) Cover(sourceKey, album string, size TileSize, bg color.Color) *Tile {
	key, ok := a.key(sourceKey, album, size, bg)
	if !ok {
		return nil
	}

	if tile, _ := a.memo.get(key); tile != nil {
		return tile
	}

	if !a.bare(&key) {
		return marked(markLoading)
	}

	return a.note(&key)
}

// Playing returns what the tile of the entry being heard shows, for drawing, and changes nothing.
// It is the note while no entry is current.
//
// Parameters:
//   - st: the playback state.
//   - size: the tile's size.
//   - bg: the color of the panel behind the tile.
//
// Returns:
//   - *Tile: the tile, as Cover gives it.
func (a *Artwork) Playing(st *playback.State, size TileSize, bg color.Color) *Tile {
	key, ref := st.Cover()

	return a.Cover(key, ref, size, bg)
}

// key returns the key of a tile the current generation can draw.
//
// The tile needs a color depth of 256 colors or more. It needs a panel of a fixed color behind it,
// and the protocol it draws with must be known.
//
// A theme that uses the terminal's own background, such as the Terminal theme, keeps the
// placeholder. A tile drawn as a picture is drawn for the terminal's cell size.
//
// Parameters:
//   - sourceKey: the key of the album's source.
//   - album: the album's Ref, or "" when unknown.
//   - size: the tile's size.
//   - bg: the color of the panel behind the tile.
//
// Returns:
//   - tileKey: the key.
//   - bool: false when the tile keeps the placeholder.
func (a *Artwork) key(sourceKey, album string, size TileSize, bg color.Color) (tileKey, bool) {
	back, fixed := bg.(color.RGBA)
	if a == nil || a.loader == nil || !fixed {
		return tileKey{}, false
	}

	if a.profile == 0 || a.gfx.protocol == 0 {
		return tileKey{}, false
	}

	key := tileKey{
		from: source.Origin{Key: sourceKey, Revision: a.revisions[sourceKey]}, album: album, size: size,
		profile: a.profile, bg: back, ink: color.RGBA{},
		protocol: a.gfx.protocol, cell: graphics.Size{Width: 0, Height: 0},
	}

	if key.protocol.Pixels() {
		key.cell = a.gfx.answers.Cell
		if !key.cell.Known() {
			key.cell = defaultCell
		}
	}

	return key, true
}

// bare reports whether a tile has no cover to show:
//   - one without an album.
//   - one whose album has no cover.
//   - one whose cover could not be loaded, until it is tried again.
//   - one whose source fetches no covers.
//
// Parameters:
//   - key: the tile.
//
// Returns:
//   - bool: whether it has none.
func (a *Artwork) bare(key *tileKey) bool {
	if key.album == "" || a.artless[key.from.Key] {
		return true
	}

	if tile, settled := a.memo.get(*key); settled {
		return tile == nil
	}

	_, failed := a.waits[coverAlbum{from: key.from, album: key.album}]

	return failed
}

// marked returns a tile that shows a mark in place of a picture.
//
// Parameters:
//   - mark: the mark.
//
// Returns:
//   - *Tile: the tile.
func marked(mark tileMark) *Tile {
	return &Tile{ink: nil, painted: "", cells: nil, size: TileSize{Cols: 0, Rows: 0}, mark: mark, image: 0}
}
