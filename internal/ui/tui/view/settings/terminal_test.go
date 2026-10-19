// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package settings

import (
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/internal/desktop/terminal"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/canvas"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/designtest"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/keymap"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/layout"
)

// noTerminals finds no terminal.
type noTerminals struct{}

// Default finds none.
func (noTerminals) Default() (terminal.Entry, error) { return terminal.Entry{}, terminal.ErrNotFound }

// Terminals lists none.
func (noTerminals) Terminals() []terminal.Entry { return nil }

// hold stores a desktop.terminal value in the view, as a read of the settings would.
func hold(t *testing.T, rig *sectionRig, choice string) {
	t.Helper()

	rig.land(t, rig.state.Write(terminalKey, choice))
}

// TestPickerText covers what the closed picker reads: System default and the preferred terminal,
// System default alone before the terminals are read, the chosen terminal's name, an ID no
// installed terminal has, and a command.
func TestPickerText(t *testing.T) {
	t.Parallel()

	rig := newSectionRig(t, "settings-desktop-120x36")
	assert.Equal(t, "System default · Konsole", rig.state.pickerText())

	for choice, want := range map[string]string{
		"kitty.desktop": "kitty", "gone.desktop": "gone.desktop", "foot --app-id gofi": "foot --app-id gofi",
	} {
		hold(t, rig, choice)
		assert.Equal(t, want, rig.state.pickerText())
	}

	rig.state.terminals = terminalChoices{preferred: "", found: nil, asked: true}
	hold(t, rig, "")
	assert.Equal(t, "System default", rig.state.pickerText())
}

// TestTerminalMenu covers the Terminal menu: enter opens it on the choice held, the list keys
// move in it, enter writes the terminal chosen, System default writes nothing in its place, esc
// closes it, the close and quit keys are left to the caller, and a click chooses an entry while
// a click elsewhere closes it.
func TestTerminalMenu(t *testing.T) {
	t.Parallel()

	rig := newSectionRig(t, "settings-desktop-120x36")
	rig.state.moveTo(terminalStop)
	rig.press(t, keymap.Enter)

	require.NotNil(t, rig.state.menu)
	assert.Equal(t, 0, rig.state.menu.cursor, "the cursor starts on the choice held")
	assert.Len(t, rig.state.menu.rows, 7)

	for _, key := range []string{keymap.Quit, keymap.Close, keymap.QuitGofi} {
		_, ok := rig.state.Type(key, "")
		assert.False(t, ok, key)
	}

	rig.typeKeys(t, keymap.Down, keymap.Down, keymap.Down, keymap.Up, keymap.Down, keymap.Enter)
	assert.Nil(t, rig.state.menu)
	assert.Equal(t, "kitty.desktop", rig.state.values.text(terminalKey))

	rig.press(t, keymap.Enter)
	assert.Equal(t, 3, rig.state.menu.cursor, "the cursor starts on kitty")
	assert.Equal(t, 3, rig.state.menu.chosen)

	rig.typeKeys(t, keymap.Esc)
	assert.Nil(t, rig.state.menu)

	rig.press(t, keymap.Enter)
	rig.land(t, mustClick(t, rig, TerminalItemZone{Index: 0}))
	assert.Empty(t, rig.state.values.text(terminalKey))

	rig.press(t, keymap.Enter)
	rig.state.Click(LineZone{Stop: 0})
	assert.Nil(t, rig.state.menu, "a click elsewhere closes the menu")

	assert.Equal(t, []string{terminalKey + "=kitty.desktop", terminalKey + "="}, rig.store.Writes())
}

// mustClick clicks a zone of the view, which takes it, and returns what the click starts.
func mustClick(t *testing.T, rig *sectionRig, tag any) tea.Cmd {
	t.Helper()

	cmd, ok := rig.state.Click(tag)
	require.True(t, ok)

	return cmd
}

// TestCustomCommand covers a command held: the menu opens on Custom command, which opens the
// field with the command to edit.
func TestCustomCommand(t *testing.T) {
	t.Parallel()

	rig := newSectionRig(t, "settings-desktop-120x36")
	hold(t, rig, "foot --app-id gofi")

	rig.state.moveTo(terminalStop)
	rig.press(t, keymap.Enter)
	assert.Equal(t, 6, rig.state.menu.cursor, "the cursor starts on Custom command")

	rig.typeKeys(t, keymap.Enter)
	require.NotNil(t, rig.state.edit)
	assert.Equal(t, "foot --app-id gofi", rig.state.edit.input.Text())
}

// TestLoadTerminals covers reading the terminals: once, none without a finder, and System
// default alone when no terminal is found.
func TestLoadTerminals(t *testing.T) {
	t.Parallel()

	rig := newSectionRig(t, "settings-desktop-120x36")
	assert.Nil(t, rig.state.loadTerminals(), "the terminals are read once")

	rig.state.terminals.asked = false
	rig.state.deps.Terminals = nil
	assert.Nil(t, rig.state.loadTerminals(), "without a finder there is nothing to read")

	rig.state.deps.Terminals = noTerminals{}
	rig.state.Update(rig.state.loadTerminals()())
	assert.Equal(t, "System default", rig.state.pickerText())

	rig.state.moveTo(terminalStop)
	rig.press(t, keymap.Enter)
	assert.Len(t, rig.state.menu.rows, 2, "System default and Custom command")
}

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
		cursor: 3, chosen: 0,
	}

	drawPickerMenu(cv, &pane, &line, open, pal)

	plain := cv.Plain()
	assert.Contains(t, plain, "kitty")
	assert.NotContains(t, plain, "System default", "the entries scroll to the cursor")
	assert.True(t, strings.HasPrefix(strings.Split(plain, "\n")[0], strings.Repeat(" ", 10)), "the menu ends at the picker")
}

// TestClickPicker covers the mouse on the Terminal picker: the Desktop board marks the picker,
// a click on it moves the cursor there and opens the menu, a click inside the menu's box between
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
