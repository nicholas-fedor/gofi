// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package canvas

import "time"

// Mover moves what a frame draws. That is a text too wide for its cells, which scrolls around, or
// an effect that loops, such as the shimmer of rows that load.
type Mover interface {
	// Scroll returns what shows of a text in a width of cells, at most that wide.
	Scroll(text string, width int) string
	// Phase returns how far a loop of a period has come, from 0 to 1, and whether motion is on.
	Phase(period time.Duration) (float64, bool)
}

// MoveWith sets what moves the frame's scrolling texts and loops, which [Canvas.Scrolled] and
// [Canvas.Phase] ask. A new canvas has none, and [Canvas.Reset] keeps it.
//
// Parameters:
//   - mover: what moves the frame, or nil to keep it all still.
func (c *Canvas) MoveWith(mover Mover) {
	c.mover = mover
}

// Phase returns how far a loop of a period has come, such as the band of a shimmer, unless motion
// is off, as it is without a mover.
//
// Parameters:
//   - period: how long the loop takes.
//
// Returns:
//   - float64: the share of the loop that has passed, from 0 to 1.
//   - bool: whether motion is on, which it is not without a mover.
func (c *Canvas) Phase(period time.Duration) (float64, bool) {
	if c.mover == nil {
		return 0, false
	}

	return c.mover.Phase(period)
}

// Scrolled returns what shows of a text that may scroll in a width of cells, such as the playing
// title. Without a mover, it is the text cut short with "…".
//
// Parameters:
//   - text: the text.
//   - width: the width in cells.
//
// Returns:
//   - string: what shows, at most width cells wide.
func (c *Canvas) Scrolled(text string, width int) string {
	if c.mover == nil {
		return Fit(text, width)
	}

	return c.mover.Scroll(text, width)
}
