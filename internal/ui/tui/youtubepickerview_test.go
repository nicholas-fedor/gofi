// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package tui

import (
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/internal/ui/theme"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/canvas"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/designtest"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/layout"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/widget/dialog"
)

// TestYouTubePickerAccent covers the picker whose menu is open: its name and arrow take the
// accent, and the dialog's key line hides, which shows while a picker has focus and no menu is
// open.
func TestYouTubePickerAccent(t *testing.T) {
	t.Parallel()

	pal := designtest.Palette(t)
	d := browserMenuBoard(t)
	area := dialogArea(120, 36)

	cv := canvas.New(120, 36, pal.Base)
	dialog.DrawFitted(cv, &area, d, pal)

	rendered := strings.Split(cv.Render(), "\n")
	assert.Equal(t, designtest.SGR(pal.Style(theme.Accent, theme.SurfaceAlt, false)), styleOf(t, rendered[13], "Brave"))
	assert.NotContains(t, cv.Plain(), pickerKeysCopy)

	d.menu.open = false
	cv = canvas.New(120, 36, pal.Base)
	dialog.DrawFitted(cv, &area, d, pal)
	assert.Contains(t, cv.Plain(), pickerKeysCopy)
}

// TestYouTubeMenuClicks covers clicks while a menu is open: an entry chooses it and closes the
// menu, the box between the entries does nothing, a click on the profile picker opens its menu
// with the browser cookies chosen, and a click elsewhere closes the menu.
func TestYouTubeMenuClicks(t *testing.T) {
	t.Parallel()

	d := browserMenuBoard(t)

	_, closed := d.Click(youtubeMenuControl)
	assert.False(t, closed)
	assert.True(t, d.menu.open)

	d.Click(youtubeMenuItems + 1)
	assert.False(t, d.menu.open)
	assert.Equal(t, "zen", d.browserName())

	d.Click(youtubeProfileControl)
	assert.Equal(t, pickerMenu{control: youtubeProfileControl, cursor: lastUsed, open: true}, d.menu)

	d.Click(youtubeNameControl)
	assert.False(t, d.menu.open, "a click elsewhere closes the menu")

	d.Click(youtubeMenuItems)
	assert.Equal(t, "zen", d.browserName(), "a closed menu takes no click")
}

// TestYouTubeMenuOverShortArea covers the menu of a dialog fitted to a short area: it hangs from
// the picker as the fitted box shows it and keeps to the area, and the menu of a dialog whose
// picker row the area leaves out does not show.
func TestYouTubeMenuOverShortArea(t *testing.T) {
	t.Parallel()

	pal := designtest.Palette(t)
	d := browserMenuBoard(t)
	area := dialogArea(120, 26)

	cv := canvas.New(120, 26, pal.Base)
	dialog.DrawFitted(cv, &area, d, pal)

	lines := strings.Split(cv.Plain(), "\n")
	box, ok := dialog.Box(cv)
	require.True(t, ok)

	entry := -1

	for row, line := range lines {
		if strings.Contains(line, "│ Whale     │") {
			entry = row
		}
	}

	require.GreaterOrEqual(t, entry, 0, "the menu shows")
	assert.Less(t, entry, area.Row+area.Height)
	assert.GreaterOrEqual(t, box.Height, 0)

	gone := canvas.New(120, 36, pal.Base)
	d.DrawOver(gone, &layout.Rect{Col: 28, Row: 0, Width: youtubeWidth, Height: 3}, pal)
	assert.NotContains(t, gone.Plain(), "Whale")
}
