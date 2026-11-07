// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package artwork

import (
	"fmt"
	"slices"
	"strings"
	"time"

	tea "charm.land/bubbletea/v2"

	"github.com/nicholas-fedor/gofi/internal/tui/components/artwork/graphics"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/canvas"
)

// SixelPainter draws the sixel images the frame places once the frame is on the screen. The
// screen's renderer knows nothing of the images. So the painter draws them again whenever the
// frame places others or places them elsewhere. It also draws them again after the screen is
// redrawn whole. Only the update loop may use it.
type SixelPainter struct {
	// planned names the pictures the last scheduled paint draws, and the screen they draw on.
	planned string
	// shown are the pictures the frame places, from the last update.
	shown []canvas.Picture
	// gen counts the scheduled paints. A paint that is not the latest is dropped.
	gen uint64
	// epoch counts the redraws of the whole screen, which clear every image.
	epoch uint64
}

// SixelPaintMsg draws the frame's sixel images, once the frame has had time to reach the screen.
type SixelPaintMsg struct {
	// gen is the paint's generation.
	gen uint64
}

// sixelPaintDelay is how long a paint waits for its frame to reach the screen, a few frames. The
// cells it draws over are then those the frame left. A burst of changes such as a scroll through
// the grid paints once.
const sixelPaintDelay = 50 * time.Millisecond

// NewSixelPainter returns a painter that has painted nothing.
//
// Returns:
//   - SixelPainter: the painter.
func NewSixelPainter() SixelPainter {
	return SixelPainter{shown: nil, planned: "", gen: 0, epoch: 0}
}

// Due returns the paint the latest plan scheduled, which draws the frame's images unless a later
// plan replaces it.
//
// Returns:
//   - SixelPaintMsg: the paint.
func (p *SixelPainter) Due() SixelPaintMsg {
	return SixelPaintMsg{gen: p.gen}
}

// Paint draws the sixel images the frame places, unless a later paint was scheduled.
//
// Parameters:
//   - msg: the paint.
//
// Returns:
//   - tea.Cmd: the sequences that draw the images, or nil.
func (p *SixelPainter) Paint(msg SixelPaintMsg) tea.Cmd {
	if msg.gen != p.gen {
		return nil
	}

	places := make([]graphics.Place, 0, len(p.shown))

	for _, pic := range p.shown {
		if tile, ok := pic.Tag.(*Tile); ok && tile.sixel != "" {
			places = append(places, graphics.Place{Image: tile.sixel, Col: pic.Col, Row: pic.Row})
		}
	}

	seq := graphics.Paint(places)
	if seq == "" {
		return nil
	}

	return tea.Raw(seq)
}

// Plan schedules a paint when one of these holds:
//   - the frame places other sixel images than the last paint drew.
//   - the frame places them elsewhere.
//   - the screen was redrawn whole since the last paint, as a resize does.
//
// A frame that places none schedules nothing, since redrawing its cells cleared the images.
//
// Returns:
//   - tea.Cmd: the paint's timer, or nil.
func (p *SixelPainter) Plan() tea.Cmd {
	plan := p.signature()
	if plan == p.planned {
		return nil
	}

	p.planned = plan
	p.gen++

	if len(p.shown) == 0 {
		return nil
	}

	due := p.Due()

	return tea.Tick(sixelPaintDelay, func(time.Time) tea.Msg { return due })
}

// Redrawn notes that the screen was redrawn whole, as a resize does. That clears every image,
// so the next plan paints them again.
func (p *SixelPainter) Redrawn() {
	p.epoch++
}

// Show takes the sixel images the frame on screen places, for the next plan and paint.
//
// Parameters:
//   - pictures: the pictures, as [canvas.Canvas.Pictures] gives them, or nil for none.
func (p *SixelPainter) Show(pictures []canvas.Picture) {
	p.shown = pictures
}

// Shown returns the sixel images the frame on screen places.
//
// Returns:
//   - []canvas.Picture: a copy of the pictures, or nil for none.
func (p *SixelPainter) Shown() []canvas.Picture {
	return slices.Clone(p.shown)
}

// signature names the pictures the frame places and where it places them. It also names the
// screen they are on, so a change to any of them shows.
//
// Returns:
//   - string: the name, or "" for a frame that places none.
func (p *SixelPainter) signature() string {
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
