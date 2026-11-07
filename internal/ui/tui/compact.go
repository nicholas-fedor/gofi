// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package tui

import (
	"github.com/nicholas-fedor/gofi/internal/playback"
	"github.com/nicholas-fedor/gofi/internal/ui/theme"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/artwork"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/canvas"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/chrome"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/layout"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/player"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/style"
)

// Compact layout geometry, from the 80x24 design board.
const (
	// compactTop is the first row of the main panel, below the header and the tab strip.
	compactTop = 2
	// compactPlayerRows is the player area: the divider, the info block and the progress row.
	compactPlayerRows = 1 + player.BlockRows + 1
	// compactShift moves the controls this far left of the center column, so the controls and
	// the volume after them balance against the Next block.
	compactShift = 3
)

// drawCompact draws the compact layout: the header, the tab strip, the open tab's panel or the
// view in its place, and the player. While the Search, Now playing or Settings view shows in the
// open tab's place, no tab is highlighted.
//
// Parameters:
//   - cv: the canvas to draw on, sized to the window.
//   - st: the playback state to show.
//   - vw: the TUI state.
//   - pal: the styles to draw with.
func drawCompact(cv *canvas.Canvas, st *playback.State, vw *view, pal *style.Palette) {
	width, height := cv.Width(), cv.Height()

	open := int(vw.tab)
	if tabHidden(vw) {
		open = 0
	}

	chrome.DrawHeader(cv, crumbsOf(vw), vw.search.Box(), layout.Compact, pal)
	chrome.DrawTabs(cv, 1, stripTabs(vw.tabs), open, pal)

	area := mainPanelRect(width, height)
	drawMainPanel(cv, &area, st, vw, pal)
	drawCompactPlayer(cv, height-compactPlayerRows, st, vw.marks.Playing(st), vw.artwork.Icons(), pal)
}

// drawCompactPlayer draws the divider and the player rows from row down, with the next track
// mirrored on the right. A radio station with no entry after it shows its description on the
// right of the last info row, above the stream's format on the live row. The info block opens the
// Now playing view, and the next track opens the Queue view.
//
// Parameters:
//   - cv: the canvas to draw on.
//   - row: the divider row.
//   - st: the playback state to show.
//   - mark: the mark that follows the current item's title, or "".
//   - icons: the pictures of the mode icons, or nil to keep the glyphs.
//   - pal: the styles to draw with.
func drawCompactPlayer(
	cv *canvas.Canvas, row int, st *playback.State, mark string, icons *artwork.ModeIcons, pal *style.Palette,
) {
	zones := chrome.PlayerZones()
	width := cv.Width()
	surface := style.On(pal.Theme, theme.Surface)

	cv.Fill(0, row, width, compactPlayerRows, surface.Base)
	player.DrawDivider(cv, row, &surface)

	area, tr := player.InsetBlock(width, row+1, width/layout.Halves-compactShift)
	free := player.DrawBlock(cv, &area, tr, st, mark, icons, zones, &surface)

	player.MarkInfoBlock(cv, area.Col, area.Row, tr, zones)

	next, ok := st.Next()
	if !ok {
		end := area.Col + area.Width

		player.DrawLiveDescription(cv, free[player.BlockRows-1], end, row+player.BlockRows, st, &surface)

		return
	}

	player.DrawNextLabel(cv, row, zones, &surface)

	lines := player.TrackLines(&next, &surface)
	player.DrawNextBlock(cv, free, area.Col+area.Width, row+1, lines[:], zones)
}

// stripTabs returns the tabs of the tab strip, as the registry lists them.
//
// Parameters:
//   - specs: the tabs' specs, in strip order.
//
// Returns:
//   - []chrome.Tab: the tabs.
func stripTabs(specs []tabSpec) []chrome.Tab {
	strip := make([]chrome.Tab, 0, len(specs))

	for i := range specs {
		strip = append(strip, chrome.Tab{Title: specs[i].title, Number: int(specs[i].kind)})
	}

	return strip
}
