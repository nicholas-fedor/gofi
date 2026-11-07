// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package settings

import (
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/internal/settings"
	"github.com/nicholas-fedor/gofi/internal/tui/designtest"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/canvas"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/layout"
)

// TestDrawPickerMenu covers the menu on a short pane: below the picker when there is no room
// above it, and scrolled to the cursor when the pane is too short for every entry.
func TestDrawPickerMenu(t *testing.T) {
	t.Parallel()

	pal := designtest.Palette(t)
	cv := canvas.New(40, 6, pal.Base)
	pane := layout.Rect{Col: 0, Row: 0, Width: 40, Height: 6}
	line := layout.Rect{Col: 0, Row: 0, Width: 40, Height: 1}

	open := &pickerMenu{
		rows: []pickerRow{
			{name: "System default", value: "", custom: false},
			{name: "Alacritty", value: "a", custom: false},
			{name: "Ghostty", value: "g", custom: false},
			{name: "kitty", value: "k", custom: false},
			{name: customCopy, value: "", custom: true},
		},
		key: settings.TerminalKey, width: pickerWidth, cursor: 3, chosen: 0, ruled: true,
	}

	drawPickerMenu(cv, &pane, &line, open, pal)

	plain := cv.Plain()
	assert.Contains(t, plain, "kitty")
	assert.NotContains(t, plain, "System default", "the entries scroll to the cursor")
	assert.True(t, strings.HasPrefix(strings.Split(plain, "\n")[0], strings.Repeat(" ", 10)), "the menu ends at the picker")
}

// TestClickPicker covers the mouse on the Terminal picker. The Desktop board marks the picker. A
// click on it moves the cursor there and opens the menu. A click inside the menu's box between
// entries keeps it open, and a second click on the picker closes it.
func TestClickPicker(t *testing.T) {
	t.Parallel()

	rig := newSectionRig(t, "settings-desktop-120x36")

	var picker any

	for _, zone := range drawnSettingsBoard(t, rig.state).Zones() {
		if _, ok := zone.Tag.(PickerZone); ok {
			picker = zone.Tag
		}
	}

	require.Equal(t, PickerZone{Stop: terminalStop}, picker)

	rig.click(t, picker)
	require.NotNil(t, rig.state.menu, "a click opens the menu")
	assert.Equal(t, terminalStop, rig.state.stop())

	rig.click(t, PickerMenuZone{})
	assert.NotNil(t, rig.state.menu, "a click inside the menu keeps it open")

	rig.click(t, picker)
	assert.Nil(t, rig.state.menu, "a second click closes the menu")
	assert.Empty(t, rig.store.Writes())
}
