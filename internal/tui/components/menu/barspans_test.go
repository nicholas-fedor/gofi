// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package menu

import (
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"

	"github.com/nicholas-fedor/gofi/internal/tui/foundations/canvas"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/layout"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/style"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/theme"
)

// TestBarZones covers where the pickers are in a panel's top border and the zones that mark them.
//
// The source picker runs to the separator and the sort picker from after it. Menus without a
// separator are the source picker whole. The source menu's names start 6 cells before the source
// picker's arrow, and the sort menu's under the sort picker's text.
func TestBarZones(t *testing.T) {
	t.Parallel()

	pal := gofiPalette(t)
	area := layout.Rect{Col: 0, Row: 0, Width: 60, Height: 4}

	var b bar

	menus := b.Segments("Local", "Year", noToggle, 80, pal)
	spec := style.Panel{
		Title: "Tracks", Count: "", Picked: "", Footer: "", Background: theme.Background, Toolbar: nil, Menus: menus,
		CountCells: 0, Dashes: 0, Focused: true,
	}
	cv := canvas.New(area.Width, area.Height, pal.Base)
	style.DrawPanel(cv, &area, &spec, pal)
	markPickers(cv, &area, menus)

	top, _, _ := strings.Cut(cv.Plain(), "\n")
	at := func(text string) any {
		zone, _ := cv.Zones().At(canvas.Width(top[:strings.Index(top, text)]), 0)

		return zone.Tag
	}

	assert.Equal(t, pickerZone{Menu: sourcePicker}, at("Local"))
	assert.Equal(t, pickerZone{Menu: sortPicker}, at("Year"))
	assert.Nil(t, at("·"))

	source, order, _ := spans(&area, menus)
	assert.Equal(t, style.MenusCol(&area, menus), source.Col)
	assert.Equal(t, sortCol(&area, menus), order.Col)
	assert.Equal(t, source.Col+canvas.Width("Local ▾")-1-6, sourceCol(&area, menus))
	assert.Equal(t, style.MenusCol(&area, nil), sourceCol(&area, nil), "no picker, no arrow")

	alone := canvas.New(area.Width, area.Height, pal.Base)
	markSourcePicker(alone, &area, menus)
	zone, _ := alone.Zones().At(order.Col, 0)
	assert.Nil(t, zone.Tag, "the sort picker takes no click")

	whole, none, _ := spans(&area, b.Segments("Local", "", noToggle, 80, pal))
	assert.Equal(t, canvas.Width("Local ▾"), whole.Width)
	assert.Equal(t, layout.Rect{}, none)
}
