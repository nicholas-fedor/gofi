// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package tui

import (
	tea "charm.land/bubbletea/v2"

	"github.com/nicholas-fedor/gofi/internal/ui/theme"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/layout"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/paging"
)

// artWant is one art tile the frame shows: an album, the tile's size, and the panel behind it.
type artWant struct {
	// source is the key of the album's source.
	source string
	// album is the album's Ref, or "" when unknown.
	album string
	// bg is the color token of the panel behind the tile.
	bg theme.Token
	// size is the tile's size.
	size tileSize
}

// loadArt loads the covers of the art tiles the frame shows that are neither drawn, loading, nor
// waiting after a failure to try again, each from its album's source. A source the TUI does not
// list, such as internet radio, or one that fetches no covers keeps the placeholder. A theme that
// changed starts a new generation of loads first, and the tiles on screen are marked as just
// used, so the memo keeps them.
//
// Returns:
//   - tea.Cmd: one command per cover to load, or nil.
func (m *Model) loadArt() tea.Cmd {
	covers := m.view.artwork
	if covers == nil || covers.loader == nil {
		return nil
	}

	covers.follow(m.palette.Theme)

	wanted := m.wantedArt()
	covers.memo.bound(len(wanted))

	var cmds []tea.Cmd

	for _, want := range wanted {
		key, ok := covers.key(want.source, want.album, want.size, m.palette.Theme.Color(want.bg))
		if !ok || covers.memo.touch(key) || covers.pending[key] || covers.waiting(key) {
			continue
		}

		src, found := m.lineup.byKey(want.source)
		if !found || src.Art == nil {
			continue
		}

		cmds = append(cmds, covers.load(key, src.Art))
	}

	return tea.Batch(append(cmds, covers.release())...)
}

// wantedArt returns the art tiles the frame shows, as render draws them: in the full layout, the
// current entry's cover in the Now playing panel, and in the main panel the cover of the Now
// playing view, of the album or playlist detail, or of every card the Albums or Playlists grid
// shows. The compact
// and mini layouts draw no cover.
//
// Returns:
//   - []artWant: the tiles, in no particular order.
func (m *Model) wantedArt() []artWant {
	if layout.For(m.width, m.height) != layout.Full {
		return nil
	}

	var wanted []artWant

	if item, playing := current(&m.state); playing {
		wanted = append(wanted, artWant{
			source: item.Source, album: item.AlbumRef, bg: theme.Surface, size: playerTile(),
		})
	}

	return append(wanted, m.panelArt()...)
}

// panelArt returns the art tiles the main panel shows, as drawMainPanel picks what it draws.
//
// Returns:
//   - []artWant: the tiles, or nil when the main panel shows none.
func (m *Model) panelArt() []artWant {
	vw := &m.view

	switch {
	case vw.welcome != nil, vw.searching:
		return nil
	case vw.nowPlaying.open:
		item, playing := current(&m.state)
		if !playing {
			return nil
		}

		return []artWant{{source: item.Source, album: item.AlbumRef, bg: theme.Background, size: nowViewTile()}}
	case vw.settings != nil, vw.tab != tabAlbums && vw.tab != tabPlaylists:
		return nil
	case vw.openShelf().detail != nil:
		album := &vw.openShelf().detail.album

		return []artWant{{source: album.Source, album: album.Ref, bg: theme.Background, size: detailTile()}}
	case vw.openShelf().grid.on:
		return m.gridArt(vw.openShelf())
	default:
		return nil
	}
}

// gridArt returns the art tiles of the cards a grid shows, as drawAlbumGrid lays them out. A
// card whose album or playlist is still loading shows no cover yet.
//
// Parameters:
//   - sh: the shelf the grid shows.
//
// Returns:
//   - []artWant: the tiles of the loaded albums in view.
func (m *Model) gridArt(sh *shelf) []artWant {
	area := mainPanelRect(m.width, m.height)
	size := gridSizeOf(area.Width, area.Height)
	rows := paging.CardRows(sh.albums.Bound(), size.cols)
	first := paging.Scrolled(sh.grid.top, sh.albumList.Cursor/size.cols, size.rows, rows) * size.cols
	cards := size.cols * size.rows

	wanted := make([]artWant, 0, cards)

	for i := first; i < first+cards; i++ {
		if album, ok := sh.albums.Row(i); ok {
			wanted = append(wanted, artWant{
				source: album.Source, album: album.Ref, bg: theme.Background, size: cardTile(),
			})
		}
	}

	return wanted
}

// cardTile returns the size of an album card's cover in the Albums grid, from the grid board.
//
// Returns:
//   - tileSize: the size.
func cardTile() tileSize {
	return tileSize{cols: albumCardWidth, rows: albumCardArtRows}
}

// detailTile returns the size of the cover in the album detail, from the detail board. A panel
// too narrow for it shows its left part.
//
// Returns:
//   - tileSize: the size.
func detailTile() tileSize {
	return tileSize{cols: detailArtCols, rows: detailArtRows}
}

// nowViewTile returns the size of the cover in the Now playing view, from its board. A panel too
// small for it shows its top left part.
//
// Returns:
//   - tileSize: the size.
func nowViewTile() tileSize {
	return tileSize{cols: nowViewArtWidth, rows: nowViewArtHeight}
}

// playerTile returns the size of the cover in the Now playing panel of the full layout, from the
// full layout boards.
//
// Returns:
//   - tileSize: the size.
func playerTile() tileSize {
	return tileSize{cols: artWidth, rows: artRows}
}
