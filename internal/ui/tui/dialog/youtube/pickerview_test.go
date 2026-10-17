// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package youtube

import (
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"

	"github.com/nicholas-fedor/gofi/internal/ui/theme"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/canvas"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/designtest"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/widget/dialog"
)

// TestYouTubePickerAccent covers the picker whose menu is open: its name and arrow take the
// accent, and the dialog's key line hides, which shows while a picker has focus and no menu is
// open.
func TestYouTubePickerAccent(t *testing.T) {
	t.Parallel()

	pal := designtest.Palette(t)
	d := browserMenuBoard(t)
	area := designtest.DialogArea()

	cv := canvas.New(120, 36, pal.Base)
	dialog.DrawFitted(cv, &area, d, pal)

	rendered := strings.Split(cv.Render(), "\n")
	assert.Equal(t, designtest.SGR(pal.Style(theme.Accent, theme.SurfaceAlt, false)), designtest.StyleAt(t, rendered[13], "Brave"))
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

	_, closed := d.Click(menuControl)
	assert.False(t, closed)
	assert.True(t, d.menu.open)

	d.Click(menuItems + 1)
	assert.False(t, d.menu.open)
	assert.Equal(t, "zen", d.browserName())

	d.Click(profileControl)
	assert.Equal(t, pickerMenu{control: profileControl, cursor: lastUsed, open: true}, d.menu)

	d.Click(nameControl)
	assert.False(t, d.menu.open, "a click elsewhere closes the menu")

	d.Click(menuItems)
	assert.Equal(t, "zen", d.browserName(), "a closed menu takes no click")
}
