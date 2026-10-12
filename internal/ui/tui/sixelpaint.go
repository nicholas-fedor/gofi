// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package tui

import (
	"fmt"
	"strings"
	"time"

	tea "charm.land/bubbletea/v2"

	"github.com/nicholas-fedor/gofi/internal/ui/tui/canvas"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/graphics"
)

// sixelPainter draws the sixel images the frame places once the frame is on the screen. The
// screen's renderer knows nothing of the images, so the painter draws them again whenever the
// frame places others or places them elsewhere, and after the screen is redrawn whole.
type sixelPainter struct {
	// planned names the pictures the last scheduled paint draws, and the screen they draw on.
	planned string
	// shown are the pictures the frame places, from the last update.
	shown []canvas.Picture
	// gen counts the scheduled paints. A paint that is not the latest is dropped.
	gen uint64
	// epoch counts the redraws of the whole screen, which clear every image.
	epoch uint64
}

// sixelPaintMsg draws the frame's sixel images, once the frame has had time to reach the screen.
type sixelPaintMsg struct {
	// gen is the paint's generation.
	gen uint64
}

// sixelPaintDelay is how long a paint waits for its frame to reach the screen: a few frames,
// so the cells it draws over are those the frame left, and a burst of changes such as a
// scroll through the grid paints once.
const sixelPaintDelay = 50 * time.Millisecond

// newSixelPainter returns a painter that has painted nothing.
//
// Returns:
//   - sixelPainter: the painter.
func newSixelPainter() sixelPainter {
	return sixelPainter{shown: nil, planned: "", gen: 0, epoch: 0}
}

// planSixels schedules a paint when the frame places other sixel images than the last paint
// drew, or places them elsewhere, or the screen was redrawn whole, as a resize does. A frame
// that places none schedules nothing, since redrawing its cells cleared the images.
//
// Parameters:
//   - msg: the message the model handled.
//
// Returns:
//   - tea.Cmd: the paint's timer, or nil.
func (m *Model) planSixels(msg tea.Msg) tea.Cmd {
	if _, resized := msg.(tea.WindowSizeMsg); resized {
		m.sixel.epoch++
	}

	plan := m.sixel.signature()
	if plan == m.sixel.planned {
		return nil
	}

	m.sixel.planned = plan
	m.sixel.gen++

	if len(m.sixel.shown) == 0 {
		return nil
	}

	gen := m.sixel.gen

	return tea.Tick(sixelPaintDelay, func(time.Time) tea.Msg { return sixelPaintMsg{gen: gen} })
}

// paintSixels draws the sixel images the frame places, unless a later paint was scheduled.
//
// Parameters:
//   - msg: the paint.
//
// Returns:
//   - tea.Cmd: the sequences that draw the images, or nil.
func (m *Model) paintSixels(msg sixelPaintMsg) tea.Cmd {
	if msg.gen != m.sixel.gen {
		return nil
	}

	places := make([]graphics.Place, 0, len(m.sixel.shown))

	for _, pic := range m.sixel.shown {
		if tile, ok := pic.Tag.(*artTile); ok && tile.sixel != "" {
			places = append(places, graphics.Place{Image: tile.sixel, Col: pic.Col, Row: pic.Row})
		}
	}

	paint := graphics.Paint(places)
	if paint == "" {
		return nil
	}

	return tea.Raw(paint)
}

// signature names the pictures the frame places, where it places them, and the screen they are
// on, so a change to any of them shows.
//
// Returns:
//   - string: the name, or "" for a frame that places none.
func (p *sixelPainter) signature() string {
	if len(p.shown) == 0 {
		return ""
	}

	var plan strings.Builder

	_, _ = fmt.Fprintf(&plan, "%d", p.epoch)

	for _, pic := range p.shown {
		_, _ = fmt.Fprintf(&plan, ";%d,%d,%d,%d,%p", pic.Col, pic.Row, pic.Width, pic.Height, pic.Tag)
	}

	return plan.String()
}
