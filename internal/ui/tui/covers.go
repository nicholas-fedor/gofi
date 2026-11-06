// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package tui

import (
	tea "charm.land/bubbletea/v2"

	"github.com/nicholas-fedor/gofi/internal/source"
	"github.com/nicholas-fedor/gofi/internal/ui/theme"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/artwork"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/layout"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/live"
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

	return covers.Fetch(m.palette.Theme, m.wantedArt(), func(key string) source.ArtFetcher {
		src, found := m.lineup.ByKey(key)
		if !found {
			return nil
		}

		return src.Art
	})
}

// wantedArt returns the art tiles the frame shows, as render draws them. In the full layout, those
// are the current entry's cover in the Now playing panel and the covers of the main panel. The main
// panel shows the cover of the Now playing view or of the album or playlist detail. It also shows
// the cover of every card the Albums or Playlists grid shows. The compact and mini layouts draw no
// cover.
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

// panelArt returns the art tiles the main panel shows: those of the part it shows, as the part's
// [tuiview.View.Art] gives them.
//
// Returns:
//   - []artwork.Want: the tiles, or nil when the main panel shows none.
func (m *Model) panelArt() []artwork.Want {
	part := m.view.shownPart()
	if part == nil {
		return nil
	}

	return part.Art(mainPanelRect(m.width, m.height))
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

// graphicsMsg handles the messages that set up how covers are drawn:
//   - what finds how the terminal draws covers, as [artwork.Artwork.Probe] does.
//   - the ui.cover_art setting after a change.
//   - the paint of the frame's sixel images.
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
	case live.CoverArtMsg:
		return covers.UseMode(msg.Mode), true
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
