// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package tui

import (
	tea "charm.land/bubbletea/v2"

	"github.com/nicholas-fedor/gofi/internal/tui/chrome"
	"github.com/nicholas-fedor/gofi/internal/tui/components/artwork"
	"github.com/nicholas-fedor/gofi/internal/tui/components/artwork/sixel"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/layout"
)

// loadArt loads the covers of the art tiles the frame shows, as [chrome.Art] lists them, each from
// its album's source, as [artwork.Artwork.Fetch] picks them. A source the TUI does not list, such
// as internet radio, or one that fetches no covers keeps the placeholder.
//
// Returns:
//   - tea.Cmd: one command per cover to load, or nil.
func (m *Model) loadArt() tea.Cmd {
	covers := m.view.artwork
	if !covers.Loads() {
		return nil
	}

	wanted := chrome.Art(m.width, m.height, &m.state, m.view.panelArt)

	return covers.Fetch(m.palette.Theme, wanted, m.follower.ArtFetcher)
}

// panelArt returns the art tiles the main panel shows in its area: those of the part it shows, as
// the part's [panelview.View.Art] gives them.
//
// Parameters:
//   - area: the main panel.
//
// Returns:
//   - []artwork.Want: the tiles, or nil when the main panel shows none.
func (vw *view) panelArt(area layout.Rect) []artwork.Want {
	part := vw.cover.ShownPart()
	if part == nil {
		return nil
	}

	return part.Art(area)
}

// graphicsMsg handles the messages of the covers:
//   - what finds how the terminal draws covers, as [artwork.Artwork.Probe] does.
//   - the ui.cover_art setting after a change.
//   - the paint of the frame's sixel images.
//   - the terminal's color depth and the tiles loads drew, as [artwork.Artwork.Take] takes them.
//
// Parameters:
//   - msg: the message.
//
// Returns:
//   - tea.Cmd: the probe and its wait, the paint, the upload of a kitty graphics image a load
//     drew, or nil.
//   - bool: whether the message was one of them.
func (m *Model) graphicsMsg(msg tea.Msg) (tea.Cmd, bool) {
	covers := m.view.artwork
	if covers == nil {
		return nil, false
	}

	switch msg := msg.(type) {
	case artwork.ModeMsg:
		return covers.UseMode(msg.Mode), true
	case sixel.PaintMsg:
		return m.sixel.Paint(msg), true
	default:
		if cmd, ok := covers.Probe(msg); ok {
			return cmd, true
		}

		return covers.Take(msg)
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
// [sixel.Painter.Plan] does. A resize redraws the screen whole.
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
