// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package tui

import (
	"github.com/nicholas-fedor/gofi/internal/playback"
	"github.com/nicholas-fedor/gofi/internal/tui/components/caption"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/canvas"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/layout"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/style"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/theme"
	panelview "github.com/nicholas-fedor/gofi/internal/tui/panel/view"
	"github.com/nicholas-fedor/gofi/internal/tui/player/transport"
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
	if part := vw.spec(vw.tab).part; part != nil {
		part.Draw(cv, area, vw.frame(st), pal)
	}
}

// frame returns what the parts' draws take beside their own state.
//
// Parameters:
//   - st: the playback state.
//
// Returns:
//   - *panelview.Frame: the frame, whose player controls do what their keys do.
func (vw *view) frame(st *playback.State) *panelview.Frame {
	return &panelview.Frame{
		Playback: st, Marks: &vw.marks, Control: func(key string) any { return transport.ControlZone{Key: key} },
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
	if part := vw.shownPart(); part != nil {
		part.Draw(cv, area, vw.frame(st), pal)

		return
	}

	style.DrawPanel(cv, area, &style.Panel{
		Title: caption.LibraryLabel, Count: "", Footer: "", Background: theme.Background, Toolbar: nil, Menus: nil,
		CountCells: 0, Dashes: 0, Focused: false,
	}, pal)
}
