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

var _ canvas.Mover = (*Motion)(nil)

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

// Phase returns how far a loop of a period has come, from 0 to 1, by the clock, such as the sweep
// of a shimmer.
//
// It asks for the frame after this one, for the next step of the loop. With motion off, the loop
// has no phase.
//
// Parameters:
//   - period: how long the loop takes.
//
// Returns:
//   - float64: the share of the loop that has passed, from 0 to 1.
//   - bool: whether motion is on.
func (m *Motion) Phase(period time.Duration) (float64, bool) {
	if m == nil || !m.on || period <= 0 {
		return 0, false
	}

	now := m.now()

	m.wake(now.Add(m.interval()))

	return float64(now.UnixNano()%int64(period)) / float64(period), true
}

// Scroll returns what shows of a text in a width of cells, as a marquee.
//
// A text that fits shows whole. One that does not rests cut short with "…" for 0.9 s from when it
// first shows, and with motion on scrolls once around, a cell each 125 ms, with three spaces
// between its end and its start, and rests again.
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

// wake notes when a marquee next moves, of which the frame keeps the earliest time.
//
// Parameters:
//   - at: when the marquee moves.
func (m *Motion) wake(at time.Time) {
	if m.due.IsZero() || at.Before(m.due) {
		m.due = at
	}
}
