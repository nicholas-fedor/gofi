// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package canvas

import (
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
)

// stepper scrolls every text by one cell, as a marquee one step in does, and stands every loop
// at its middle.
type stepper struct{}

// Scroll returns the text from its second cell, cut to a width.
//
// Parameters:
//   - text: the text.
//   - width: the width in cells.
//
// Returns:
//   - string: the cells.
func (stepper) Scroll(text string, width int) string {
	return Loop(text, 1, width)
}

// Phase stands every loop at its middle.
//
// Returns:
//   - float64: half the loop.
//   - bool: always true.
func (stepper) Phase(time.Duration) (float64, bool) {
	return 0.5, true
}

// TestScrolled covers a text that may scroll and a loop: cut short with "…" and still while the
// canvas has no mover, and as its mover shows them with one. Reset keeps the mover.
func TestScrolled(t *testing.T) {
	t.Parallel()

	c := New(4, 1, Style{})
	assert.Equal(t, "Mas…", c.Scrolled("Massive", 4))

	_, moving := c.Phase(time.Second)
	assert.False(t, moving)

	c.MoveWith(stepper{})
	c.Reset(4, 1, Style{})
	assert.Equal(t, "assi", c.Scrolled("Massive", 4))

	phase, moving := c.Phase(time.Second)
	assert.True(t, moving)
	assert.InDelta(t, 0.5, phase, 0)
}
