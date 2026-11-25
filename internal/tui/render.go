// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package tui

import (
	"github.com/nicholas-fedor/gofi/internal/playback"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/canvas"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/layout"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/style"
	"github.com/nicholas-fedor/gofi/internal/tui/screen/frame"
)

// newRegions returns the regions of the model's screen, which show its main panel, its Up next
// panel, its dialogs, its toasts, its covers and its help overlay.
//
// Returns:
//   - *frame.Regions: the regions, with the main panel in focus.
func (m *Model) newRegions() *frame.Regions {
	return frame.New(&frame.Deps{
		Panel: m.view.panel, UpNext: m.view.upNext, Dialogs: m.view.dialogs, Toasts: &m.view.toasts,
		Art: m.view.artwork, Help: &m.view.help, Side: &m.view.sidebar, Follower: m.follower,
	})
}

// renderOn draws one frame on a canvas of the frame's size, which it clears first, as the regions
// show the TUI state.
//
// Parameters:
//   - cv: the canvas, whose size is the window's.
//   - st: the playback state to show.
//   - regions: the regions of the screen.
//   - pal: the styles to draw with.
func renderOn(cv *canvas.Canvas, st *playback.State, regions *frame.Regions, pal *style.Palette) {
	frame.Draw(cv, regions.Values(st, layout.For(cv.Width(), cv.Height()), pal), pal)
}
