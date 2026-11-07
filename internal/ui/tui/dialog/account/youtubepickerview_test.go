// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package account

import (
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"

	"github.com/nicholas-fedor/gofi/internal/ui/tui/canvas"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/designtest"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/foundations/theme"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/widget/dialog"
)

// TestYouTubePickerAccent covers the picker whose menu is open. Its name and arrow take the
// accent, and the dialog's key line hides. The key line shows while a picker has focus and no menu
// is open.
func TestYouTubePickerAccent(t *testing.T) {
	t.Parallel()

	pal := designtest.Palette(t)
	d, f := browserMenuBoard(t)
	area := designtest.DialogArea()

	cv := canvas.New(120, 36, pal.Base)
	dialog.DrawFitted(cv, &area, d, pal)

	rendered := strings.Split(cv.Render(), "\n")
	assert.Equal(t, designtest.SGR(pal.Style(theme.Accent, theme.SurfaceAlt, false)), designtest.StyleAt(t, rendered[13], "Brave"))
	assert.NotContains(t, cv.Plain(), pickerKeysCopy)

	f.menu.open = false
	cv = canvas.New(120, 36, pal.Base)
	dialog.DrawFitted(cv, &area, d, pal)
	assert.Contains(t, cv.Plain(), pickerKeysCopy)
}

// TestYouTubeMenuClicks covers clicks while a menu is open. An entry chooses it and closes the
// menu. The box between the entries does nothing. A click on the profile picker opens its menu
// with the browser cookies chosen. A click elsewhere closes the menu.
func TestYouTubeMenuClicks(t *testing.T) {
	t.Parallel()

	d, f := browserMenuBoard(t)

	_, closed := d.Click(menuControl)
	assert.False(t, closed)
	assert.True(t, f.menu.open)

	d.Click(menuItems + 1)
	assert.False(t, f.menu.open)
	assert.Equal(t, "zen", f.browserName())

	d.Click(profileControl)
	assert.Equal(t, pickerMenu{control: profileControl, cursor: lastUsed, open: true}, f.menu)

	d.Click(nameControl)
	assert.False(t, f.menu.open, "a click elsewhere closes the menu")

	d.Click(menuItems)
	assert.Equal(t, "zen", f.browserName(), "a closed menu takes no click")
}
