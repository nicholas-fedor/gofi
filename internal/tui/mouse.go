// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package tui

import (
	"time"

	"github.com/nicholas-fedor/gofi/internal/tui/components/artwork/graphics"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/canvas"
	"github.com/nicholas-fedor/gofi/internal/tui/screen/mouse"
)

// newMouse returns the mouse of the model, which times double-clicks with the model's clock and
// acts on its main panel, its players, its dialogs and its overlays.
//
// Returns:
//   - *mouse.Mouse: the mouse, with no zones and no click.
func (m *Model) newMouse() *mouse.Mouse {
	return mouse.New(&mouse.Deps{
		Clock: func() time.Time { return m.view.now() }, State: m.snapshot,
		Size: func() (int, int) { return m.width, m.height }, Key: m.key,
		Panel: m.view.panel, Keys: m.keys, UpNext: m.view.upNext, Dialogs: m.view.dialogs,
		Toasts: &m.view.toasts, Help: &m.view.help, On: m.opts.Mouse,
	})
}

// frame draws the current frame. While the progress bar is dragged, the bar and the elapsed
// time show the position under the pointer, which the release seeks to.
//
// Returns:
//   - *canvas.Canvas: the frame, with its zones.
func (m *Model) frame() *canvas.Canvas {
	st := m.state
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

	renderOn(m.canvas, &st, m.regions, pal)

	return m.canvas
}

// keepZones keeps what the next messages need of the frame the model now draws. It keeps the
// frame's zones, which the next mouse message is looked up in, and the sixel images it places. It
// keeps the frame too, for View to render. While ui.mouse is off, no mouse message comes and no
// zone is kept. While covers draw otherwise than as sixel, the frame places no image.
func (m *Model) keepZones() {
	sixel := m.view.artwork.Protocol() == graphics.Sixel
	mouseOn := m.mouse.On()

	m.drawn = nil
	m.sixel.Show(nil)

	if !mouseOn && !sixel {
		return
	}

	cv := m.frame()

	m.drawn = cv

	if mouseOn {
		m.mouse.Keep(cv.Zones())
	}

	if sixel {
		m.sixel.Show(cv.Pictures())
	}
}
