// Copyright (c) 2026 - Nicholas Fedor <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package tui

import (
	"github.com/nicholas-fedor/gofi/internal/playback"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/canvas"
)

// render draws one frame of the given size.
func render(width, height int, st *playback.State, v *view, p *palette) *canvas.Canvas {
	c := canvas.New(width, height, p.base)

	if width < minWidth || height < minHeight {
		drawTooSmall(c, p)

		return c
	}

	drawMini(c, st, v, p)

	return c
}
