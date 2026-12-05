// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package details

import (
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/internal/tui/components/box"
	"github.com/nicholas-fedor/gofi/internal/tui/designtest"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/canvas"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/layout"
	"github.com/nicholas-fedor/gofi/internal/tui/overlay/dialog"
)

// TestDraw covers the dialog drawn in the middle of the area, titled with the track:
//   - as wide as its widest row, with the labels in a column and the values after them.
//   - Close at the bottom right takes clicks.
//   - in a narrow area, a value too long ends in an ellipsis.
func TestDraw(t *testing.T) {
	t.Parallel()

	asked := boardAsk()
	d := newDialog(&asked, time.Now)
	pal := designtest.Palette(t)
	area := designtest.DialogArea()
	cv := canvas.New(area.Width, area.Height, pal.Base)

	d.Draw(cv, &area, pal)

	rect, ok := box.Drawn(cv)
	require.True(t, ok)

	rows := strings.Split(cv.Plain(), "\n")
	assert.Contains(t, rows[rect.Row], "╭─ Dissolved Girl ─")
	assert.Contains(t, rows[rect.Row+box.TextRow], "│  Artist      Massive Attack")
	assert.Contains(t, rows[rect.Row+box.TextRow+9], "File        /music/Massive Attack/Mezzanine/06 Dissolved Girl.flac  │")
	assert.Contains(t, rows[rect.Row+rect.Height-1-box.ButtonsUp], "Close   │")
	assert.Equal(t, 10+box.Chrome, rect.Height)

	zone, ok := cv.Zones().At(rect.Col+rect.Width-box.Inset-2, rect.Row+rect.Height-1-box.ButtonsUp)
	require.True(t, ok)
	assert.Equal(t, dialog.ControlZone{Index: closeControl}, zone.Tag)

	narrow := layout.Rect{Col: 0, Row: 0, Width: 50, Height: area.Height}
	cv = canvas.New(narrow.Width, narrow.Height, pal.Base)

	d.Draw(cv, &narrow, pal)

	assert.Contains(t, cv.Plain(), "File        /music/Massive Attack/Mezzanine…  │")
}
