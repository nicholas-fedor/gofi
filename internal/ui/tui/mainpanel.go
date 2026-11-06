// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package tui

import (
	"github.com/nicholas-fedor/gofi/internal/playback"
	"github.com/nicholas-fedor/gofi/internal/ui/theme"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/canvas"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/layout"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/style"
	tuiview "github.com/nicholas-fedor/gofi/internal/ui/tui/view"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/widget/table"
)

// drawMainPanel draws the main panel of the compact and full layouts. While the Search view, the
// Now playing view or the Settings view shows in place of the open tab, it draws that view.
// Otherwise it draws the open view's panel, with the add source menu over the Sources panel while
// it is open. The Add to playlist menu shows over the view while it is open.
//
// Parameters:
//   - cv: the canvas to draw on.
//   - area: where the panel goes.
//   - st: the playback state, which marks the playing album.
//   - vw: the TUI state.
//   - pal: the styles to draw with.
func drawMainPanel(cv *canvas.Canvas, area *layout.Rect, st *playback.State, vw *view, pal *style.Palette) {
	if vw.addTo.Showing() {
		defer drawAddTo(cv, area, vw, pal)
	}

	if tabHidden(vw) {
		drawCover(cv, area, st, vw, pal)

		return
	}

	drawTabPanel(cv, area, st, vw, pal)
}

// drawTabPanel draws the panel of the open tab, with the add source menu over the Sources panel
// while it is open.
//
// Parameters:
//   - cv: the canvas to draw on.
//   - area: where the panel goes.
//   - st: the playback state, which marks what plays.
//   - vw: the TUI state.
//   - pal: the styles to draw with.
func drawTabPanel(cv *canvas.Canvas, area *layout.Rect, st *playback.State, vw *view, pal *style.Palette) {
	spec := vw.spec(vw.tab)
	if spec.part != nil {
		spec.part.Draw(cv, area, vw.frame(st), pal)

		return
	}

	if draw := spec.draw; draw != nil {
		draw(cv, area, st, vw, pal)
	}
}

// frame returns what the parts' draws take beside their own state.
//
// Parameters:
//   - st: the playback state.
//
// Returns:
//   - *tuiview.Frame: the frame, whose player controls do what their keys do.
func (vw *view) frame(st *playback.State) *tuiview.Frame {
	return &tuiview.Frame{
		Playback: st, Marks: &vw.marks, Control: func(key string) any { return transportZone{key: key} },
		Covers: vw.artwork,
	}
}

// drawCover draws the view that shows in place of the open tab: the empty Library panel the
// first run's Welcome dialog shows over, or the Search, the Now playing or the Settings view.
//
// Parameters:
//   - cv: the canvas to draw on.
//   - area: where the panel goes.
//   - st: the playback state, which the Now playing view shows.
//   - vw: the TUI state.
//   - pal: the styles to draw with.
func drawCover(cv *canvas.Canvas, area *layout.Rect, st *playback.State, vw *view, pal *style.Palette) {
	switch {
	case vw.welcome != nil:
		style.DrawPanel(cv, area, &style.Panel{
			Title: sidebarTitle, Count: "", Footer: "", Background: theme.Background, Toolbar: nil, Menus: nil,
			CountCells: 0, Dashes: 0, Focused: false,
		}, pal)
	case vw.search.Showing():
		drawSearchTab(cv, area, vw, pal)
	case vw.nowPlaying.Open:
		drawNowPlayingTab(cv, area, st, vw, pal)
	default:
		drawSettingsTab(cv, area, vw, pal)
	}
}

// panelHeight returns the height of the main panel, border included. The compact layout keeps
// the header and the tab strip above it and the player below it, and the full layout keeps the
// header above it and the Now playing panel below it. Both take seven rows.
//
// Parameters:
//   - height: the window height.
//
// Returns:
//   - int: the panel height.
func panelHeight(height int) int {
	return height - compactTop - compactPlayerRows
}

// listRows returns how many list rows fit in the main panel.
//
// Parameters:
//   - height: the window height.
//
// Returns:
//   - int: the number of visible rows.
func listRows(height int) int {
	return panelHeight(height) - style.BorderCells - table.HeaderRows
}

// searchRows returns how many lines of results fit inside the Search view's panel, which takes
// the main panel's place.
//
// Parameters:
//   - height: the window height.
//
// Returns:
//   - int: the number of lines.
func searchRows(height int) int {
	return panelHeight(height) - style.BorderCells
}

// mainPanelRect returns where the main panel goes, border included: below the header and the tab
// strip across the window in the compact layout, and below the header right of the sidebar in
// the full layout.
//
// Parameters:
//   - width: the window width.
//   - height: the window height.
//
// Returns:
//   - layout.Rect: the main panel.
func mainPanelRect(width, height int) layout.Rect {
	if layout.For(width, height) != layout.Full {
		return layout.Rect{Col: 0, Row: compactTop, Width: width, Height: panelHeight(height)}
	}

	return layout.Rect{
		Col: layout.SidebarWidth, Row: fullTop, Width: mainPanelWidth(width, height), Height: panelHeight(height),
	}
}

// mainPanelWidth returns the width of the main panel, border included: the whole window in the
// compact layout, and in the full layout the window less the sidebar, and less the Up next panel
// where it shows.
//
// Parameters:
//   - width: the window width.
//   - height: the window height.
//
// Returns:
//   - int: the panel width.
func mainPanelWidth(width, height int) int {
	if layout.For(width, height) != layout.Full {
		return width
	}

	main := width - layout.SidebarWidth
	if layout.ShowsUpNext(width, height) {
		main -= upNextWidth
	}

	return main
}
