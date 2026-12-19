// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package motion

import (
	"time"

	tea "charm.land/bubbletea/v2"

	"github.com/nicholas-fedor/gofi/internal/tui/foundations/canvas"
)

// Marquee timing and look.
const (
	// marqueeRest is how long a cut text rests, cut short with "…", before it scrolls once around.
	marqueeRest = 900 * time.Millisecond
	// marqueeStep is how long a scrolling text takes to move one cell.
	marqueeStep = 125 * time.Millisecond
	// marqueeGap is what shows between the end of a scrolling text and its start.
	marqueeGap = "   "
)

var _ canvas.Scroller = (*Motion)(nil)

// Drawn ends the drawing of a frame. It forgets the marquees the frame did not draw, so a text that
// shows again later starts at rest. It returns the frame the next move of a marquee needs.
//
// Returns:
//   - tea.Cmd: the command that delivers the [FrameMsg] a marquee needs, or nil for none.
func (m *Motion) Drawn() tea.Cmd {
	if m == nil {
		return nil
	}

	clear(m.shown)

	m.shown, m.drawing = m.drawing, m.shown

	due := m.due

	m.due = time.Time{}

	if !m.on || due.IsZero() {
		return nil
	}

	return m.schedule(due)
}

// Scroll returns what shows of a text in a width of cells, as a marquee. A text that fits shows
// whole. One that does not rests cut short with "…" for 0.9 s from when it first shows, then
// scrolls once around, a cell each 125 ms, with three spaces between its end and its start, and
// rests again. With motion off, it rests.
//
// Parameters:
//   - text: the text.
//   - width: the width in cells.
//
// Returns:
//   - string: what shows, at most width cells wide.
func (m *Motion) Scroll(text string, width int) string {
	if m == nil || !m.on || width <= 1 || canvas.Width(text) <= width {
		return canvas.Fit(text, width)
	}

	now := m.now()

	since, ok := m.drawing[text]
	if !ok {
		if since, ok = m.shown[text]; !ok {
			since = now
		}

		m.drawing[text] = since
	}

	loop := text + marqueeGap
	round := marqueeRest + time.Duration(canvas.Width(loop))*marqueeStep
	into := now.Sub(since) % round

	if into < marqueeRest {
		m.wake(now.Add(marqueeRest - into))

		return canvas.Fit(text, width)
	}

	moving := into - marqueeRest

	m.wake(now.Add(marqueeStep - moving%marqueeStep))

	return canvas.Loop(loop, int(moving/marqueeStep), width)
}

// wake notes when a marquee next moves. The frame keeps the earliest such time.
//
// Parameters:
//   - at: when the marquee moves.
func (m *Motion) wake(at time.Time) {
	if m.due.IsZero() || at.Before(m.due) {
		m.due = at
	}
}
