// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package playlistname

import (
	"testing"

	"github.com/stretchr/testify/assert"

	"github.com/nicholas-fedor/gofi/internal/tui/components/form"
	"github.com/nicholas-fedor/gofi/internal/tui/designtest"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/canvas"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/layout"
)

// TestDialogDraw covers the dialog drawn in the middle of its area, as the New playlist board
// draws it. It shows its title and the Name field with its text. Cancel and the save sit at its
// bottom right. Its blank rows are a one-field form's.
func TestDialogDraw(t *testing.T) {
	t.Parallel()

	pal := designtest.Palette(t)
	d, _ := testDialog(t, nil)
	d.Paste("Trip Hop")

	cv := canvas.New(96, 29, pal.Base)
	d.Draw(cv, &layout.Rect{Col: 0, Row: 0, Width: 96, Height: 29}, pal)

	frame := cv.Plain()
	assert.Contains(t, frame, "╭─ New playlist ─")
	assert.Contains(t, frame, "Name")
	assert.Contains(t, frame, "Trip Hop")
	assert.Contains(t, frame, "Cancel    Create")
	assert.Equal(t, form.Gaps(1), d.Gaps())
}
