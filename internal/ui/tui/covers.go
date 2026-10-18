// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package tui

import (
	tea "charm.land/bubbletea/v2"

	"github.com/nicholas-fedor/gofi/internal/sources"
	"github.com/nicholas-fedor/gofi/internal/ui/theme"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/artwork"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/layout"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/view/albumdetail"
	albumsview "github.com/nicholas-fedor/gofi/internal/ui/tui/view/albums"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/view/nowplaying"
)

// loadArt loads the covers of the art tiles the frame shows, each from its album's source, as
// [artwork.Artwork.Fetch] picks them. A source the TUI does not list, such as internet radio, or
// one that fetches no covers keeps the placeholder.
//
// Returns:
//   - tea.Cmd: one command per cover to load, or nil.
func (m *Model) loadArt() tea.Cmd {
	covers := m.view.artwork
	if !covers.Loads() {
		return nil
	}

	return covers.Fetch(m.palette.Theme, m.wantedArt(), func(key string) sources.ArtFetcher {
		src, found := m.lineup.byKey(key)
		if !found {
			return nil
		}

		return src.Art
	})
}

// wantedArt returns the art tiles the frame shows, as render draws them: in the full layout, the
// current entry's cover in the Now playing panel, and in the main panel the cover of the Now
// playing view, of the album or playlist detail, or of every card the Albums or Playlists grid
// shows. The compact
// and mini layouts draw no cover.
//
// Returns:
//   - []artwork.Want: the tiles, in no particular order.
func (m *Model) wantedArt() []artwork.Want {
	if layout.For(m.width, m.height) != layout.Full {
		return nil
	}

	var wanted []artwork.Want

	if item, playing := m.state.NowPlaying(); playing {
		wanted = append(wanted, artwork.Want{
			Source: item.Source, Album: item.AlbumRef, BG: theme.Surface, Size: playerTile(),
		})
	}

	return append(wanted, m.panelArt()...)
}

// panelArt returns the art tiles the main panel shows, as drawMainPanel picks what it draws.
//
// Returns:
//   - []artwork.Want: the tiles, or nil when the main panel shows none.
func (m *Model) panelArt() []artwork.Want {
	vw := &m.view

	switch {
	case vw.welcome != nil, vw.search.Showing():
		return nil
	case vw.nowPlaying.Open:
		item, playing := m.state.NowPlaying()
		if !playing {
			return nil
		}

		return []artwork.Want{
			{Source: item.Source, Album: item.AlbumRef, BG: theme.Background, Size: nowplaying.Tile()},
		}
	case vw.settings != nil, vw.tab != tabAlbums && vw.tab != tabPlaylists:
		return nil
	default:
		return m.listArt()
	}
}

// listArt returns the art tiles the Albums tab or the Playlists view shows: the cover of its
// detail while it shows, or the covers of the grid's cards while the grid shows.
//
// Returns:
//   - []artwork.Want: the tiles, or nil while the list shows.
func (m *Model) listArt() []artwork.Want {
	vw := &m.view

	if album, ok := vw.detailAlbum(); ok {
		return []artwork.Want{{Source: album.Source, Album: album.Ref, BG: theme.Background, Size: albumdetail.Tile()}}
	}

	switch {
	case vw.tab == tabAlbums && vw.albums.GridOn():
		area := mainPanelRect(m.width, m.height)

		return cardArt(vw.albums.Shown(area.Width, area.Height))
	case vw.tab == tabPlaylists && vw.lists.grid.On():
		return m.playlistGridArt()
	default:
		return nil
	}
}

// playlistGridArt returns the art tiles of the cards the Playlists grid shows, as
// drawPlaylistGrid lays them out. A card whose playlist is still loading shows no cover yet.
//
// Returns:
//   - []artwork.Want: the tiles of the loaded playlists in view.
func (m *Model) playlistGridArt() []artwork.Want {
	lists := m.view.lists
	area := mainPanelRect(m.width, m.height)
	first, cards := lists.grid.Span(area.Width, area.Height, lists.list.Cursor, lists.playlists.Bound())
	shown := make([]sources.Album, 0, cards)

	for i := first; i < first+cards; i++ {
		if playlist, ok := lists.playlists.Row(i); ok {
			shown = append(shown, playlist)
		}
	}

	return cardArt(shown)
}

// cardArt returns the art tiles of a grid's cards.
//
// Parameters:
//   - shown: the albums or playlists of the cards in view.
//
// Returns:
//   - []artwork.Want: one tile per card.
func cardArt(shown []sources.Album) []artwork.Want {
	wanted := make([]artwork.Want, 0, len(shown))

	for i := range shown {
		wanted = append(wanted, artwork.Want{
			Source: shown[i].Source, Album: shown[i].Ref, BG: theme.Background, Size: albumsview.CardTile(),
		})
	}

	return wanted
}

// playerTile returns the size of the cover in the Now playing panel of the full layout, from the
// full layout boards.
//
// Returns:
//   - artwork.TileSize: the size.
func playerTile() artwork.TileSize {
	return artwork.TileSize{Cols: artWidth, Rows: artRows}
}

// artMsg takes in the terminal's color depth and the tiles loads drew, as
// [artwork.Artwork.Take] does.
//
// Parameters:
//   - msg: the message.
//
// Returns:
//   - tea.Cmd: the upload of a kitty graphics image a load drew, or nil.
//   - bool: whether the message was one of the covers'.
func (m *Model) artMsg(msg tea.Msg) (tea.Cmd, bool) {
	if m.view.artwork == nil {
		return nil, false
	}

	return m.view.artwork.Take(msg)
}

// graphicsMsg handles what finds how the terminal draws covers, as [artwork.Artwork.Probe]
// does, the ui.cover_art setting after a change, and the paint of the frame's sixel images.
//
// Parameters:
//   - msg: the message.
//
// Returns:
//   - tea.Cmd: the probe and its wait, or the paint, or nil.
//   - bool: whether the message was one of them.
func (m *Model) graphicsMsg(msg tea.Msg) (tea.Cmd, bool) {
	covers := m.view.artwork
	if covers == nil {
		return nil, false
	}

	switch msg := msg.(type) {
	case coverArtMsg:
		return covers.UseMode(msg.mode), true
	case artwork.SixelPaintMsg:
		return m.sixel.Paint(msg), true
	default:
		return covers.Probe(msg)
	}
}

// askCellSize asks the terminal its cell size again after a resize, as
// [artwork.Artwork.AskCellSize] does.
//
// Parameters:
//   - msg: the message the model handled.
//
// Returns:
//   - tea.Cmd: the question, or nil.
func (m *Model) askCellSize(msg tea.Msg) tea.Cmd {
	if _, resized := msg.(tea.WindowSizeMsg); !resized || m.view.artwork == nil {
		return nil
	}

	return m.view.artwork.AskCellSize()
}

// planSixels schedules a paint of the sixel images the frame places, as
// [artwork.SixelPainter.Plan] does. A resize redraws the screen whole.
//
// Parameters:
//   - msg: the message the model handled.
//
// Returns:
//   - tea.Cmd: the paint's timer, or nil.
func (m *Model) planSixels(msg tea.Msg) tea.Cmd {
	if _, resized := msg.(tea.WindowSizeMsg); resized {
		m.sixel.Redrawn()
	}

	return m.sixel.Plan()
}

// Farewell returns the sequences that delete every kitty graphics image gofi uploaded, for the
// terminal to free their data as gofi quits. It returns "" when gofi uploaded none.
//
// Returns:
//   - string: the sequences.
func (m *Model) Farewell() string {
	return m.view.artwork.Farewell()
}
