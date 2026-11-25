// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package panel

import (
	"github.com/nicholas-fedor/gofi/internal/playback"
	"github.com/nicholas-fedor/gofi/internal/tui/components/artwork"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/canvas"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/layout"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/style"
	"github.com/nicholas-fedor/gofi/internal/tui/panel/view"
)

// Draw draws the main panel of the compact and full layouts.
//
// While the Search view, the Now playing view or the Settings view shows in place of the open tab,
// it draws that view. Otherwise it draws the open view's panel, with the add source menu over the
// Sources panel while it is open. The Add to playlist menu shows over the view while it is open.
//
// Parameters:
//   - cv: the canvas to draw on.
//   - area: where the panel goes.
//   - st: the playback state, which marks the playing album.
//   - covers: the album covers the art tiles draw, or nil to draw only placeholders.
//   - pal: the styles to draw with.
func (p *Panel) Draw(
	cv *canvas.Canvas, area *layout.Rect, st *playback.State, covers *artwork.Artwork, pal *style.Palette,
) {
	if p.addTo.Showing() {
		defer p.addTo.Draw(cv, area, pal)
	}

	if p.cover.TabHidden() {
		p.cover.Draw(cv, area, p.frame(st, covers), pal)

		return
	}

	p.tabs.Draw(cv, area, p.frame(st, covers), pal)
}

// frame returns what the views' draws take beside their own state.
//
// The covers stay a *artwork.Artwork inside the frame, so a nil one still reads as covers that draw
// only placeholders, as the compact layout's views draw them.
//
// Parameters:
//   - st: the playback state.
//   - covers: the album covers, or nil.
//
// Returns:
//   - *view.Frame: the frame, whose player controls do what their keys do.
func (p *Panel) frame(st *playback.State, covers *artwork.Artwork) *view.Frame {
	return &view.Frame{Playback: st, Marks: &p.marks, Control: p.control, Covers: covers}
}
