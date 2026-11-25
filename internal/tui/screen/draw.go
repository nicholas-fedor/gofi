// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package screen

import (
	"github.com/nicholas-fedor/gofi/internal/tui/components/artwork/graphics"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/canvas"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/layout"
	"github.com/nicholas-fedor/gofi/internal/tui/screen/frame"
)

// Frame draws the current frame. While the progress bar is dragged, the bar and the elapsed time
// show the position under the pointer, which the release seeks to.
//
// Returns:
//   - *canvas.Canvas: the frame, with its zones, which the next frame draws over.
func (m *Model) Frame() *canvas.Canvas {
	st := *m.state
	if pos, ok := m.mouse.Dragged(); ok {
		st.Position = pos
	}

	pal := m.themes.Palette()

	// One canvas serves every frame: the frame it held before has been rendered by now.
	if m.canvas == nil {
		m.canvas = canvas.New(m.width, m.height, pal.Base)
	} else {
		m.canvas.Reset(m.width, m.height, pal.Base)
	}

	frame.Draw(m.canvas, m.regions.Values(&st, layout.For(m.width, m.height), pal), pal)

	return m.canvas
}

// keepZones keeps what the next messages need of the frame the model now draws. It keeps the
// frame's zones, which the next mouse message is looked up in, and the sixel images it places. It
// keeps the frame too, for View to render. While ui.mouse is off, no mouse message comes and no
// zone is kept. While covers draw otherwise than as sixel, the frame places no image.
func (m *Model) keepZones() {
	sixel := m.art.Protocol() == graphics.Sixel
	mouseOn := m.mouse.On()

	m.drawn = nil
	m.art.ShowSixels(nil)

	if !mouseOn && !sixel {
		return
	}

	cv := m.Frame()

	m.drawn = cv

	if mouseOn {
		m.mouse.Keep(cv.Zones())
	}

	if sixel {
		m.art.ShowSixels(cv.Pictures())
	}
}
