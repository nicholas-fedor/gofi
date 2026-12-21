// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package youtube

import (
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"

	"github.com/nicholas-fedor/gofi/internal/tui/components/box"
	"github.com/nicholas-fedor/gofi/internal/tui/designtest"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/canvas"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/theme"
)

// TestYouTubePickerAccent covers the picker whose menu is open. Its name and arrow take the accent,
// and the dialog's key line hides. The key line shows while a picker has focus and no menu is open.
func TestYouTubePickerAccent(t *testing.T) {
	t.Parallel()

	pal := designtest.Palette(t)
	f := browserMenuBoard(t)
	area := designtest.DialogArea()

	cv := canvas.New(120, 36, pal.Base)
	box.DrawFitted(cv, &area, titled(f), pal)

	rendered := strings.Split(cv.Render(), "\n")
	assert.Equal(t, designtest.SGR(pal.Style(theme.Accent, theme.SurfaceAlt, false)), designtest.StyleAt(t, rendered[13], "Brave"))
	assert.NotContains(t, cv.Plain(), pickerKeysCopy)

	f.menu.open = false
	cv = canvas.New(120, 36, pal.Base)
	box.DrawFitted(cv, &area, titled(f), pal)
	assert.Contains(t, cv.Plain(), pickerKeysCopy)
}

// TestYouTubeMenuClicks covers clicks while a menu is open. An entry chooses it and closes the
// menu, the box between the entries does nothing, and a click elsewhere closes the menu. A click on
// the profile picker opens its menu with the browser cookies chosen.
func TestYouTubeMenuClicks(t *testing.T) {
	t.Parallel()

	f := browserMenuBoard(t)

	assert.Equal(t, Press{Submit: false, Closed: false}, f.Click(menuControl))
	assert.True(t, f.menu.open)

	f.Click(menuItems + 1)
	assert.False(t, f.menu.open)
	assert.Equal(t, "zen", f.browserName())

	f.Click(profileControl)
	assert.Equal(t, pickerMenu{control: profileControl, cursor: lastUsed, open: true}, f.menu)

	f.Click(nameControl)
	assert.False(t, f.menu.open, "a click elsewhere closes the menu")

	f.Click(menuItems)
	assert.Equal(t, "zen", f.browserName(), "a closed menu takes no click")
}
