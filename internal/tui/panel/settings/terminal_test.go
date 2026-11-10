// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package settings

import (
	"testing"

	tea "charm.land/bubbletea/v2"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/internal/desktop/terminal"
	"github.com/nicholas-fedor/gofi/internal/settings"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/keymap"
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

	rig.land(t, rig.state.write(settings.TerminalKey, choice))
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

// TestTerminalMenu covers the Terminal menu. Enter opens it on the choice held, and the list keys
// move in it. Enter writes the terminal chosen, and System default writes nothing in its place.
// Esc closes it, and the close and quit keys are left to the caller. A click chooses an entry,
// and a click elsewhere closes the menu.
func TestTerminalMenu(t *testing.T) {
	t.Parallel()

	rig := newSectionRig(t, "settings-desktop-120x36")
	rig.state.moveTo(terminalStop)
	rig.press(t, keymap.Enter)

	require.NotNil(t, rig.state.menu)
	assert.Equal(t, 0, rig.state.menu.cursor, "the cursor starts on the choice held")
	assert.Len(t, rig.state.menu.rows, 7)

	for _, key := range []string{keymap.Quit, keymap.Close, keymap.QuitGofi} {
		_, ok := rig.state.typeKey(key, "")
		assert.False(t, ok, key)
	}

	rig.typeKeys(t, keymap.Down, keymap.Down, keymap.Down, keymap.Up, keymap.Down, keymap.Enter)
	assert.Nil(t, rig.state.menu)
	assert.Equal(t, "kitty.desktop", rig.state.values.Text(settings.TerminalKey))

	rig.press(t, keymap.Enter)
	assert.Equal(t, 3, rig.state.menu.cursor, "the cursor starts on kitty")
	assert.Equal(t, 3, rig.state.menu.chosen)

	rig.typeKeys(t, keymap.Esc)
	assert.Nil(t, rig.state.menu)

	rig.press(t, keymap.Enter)
	rig.land(t, mustClick(t, rig, PickerItemZone{Index: 0}))
	assert.Empty(t, rig.state.values.Text(settings.TerminalKey))

	rig.press(t, keymap.Enter)
	rig.state.Click(LineZone{Stop: 0})
	assert.Nil(t, rig.state.menu, "a click elsewhere closes the menu")

	assert.Equal(t, []string{settings.TerminalKey + "=kitty.desktop", settings.TerminalKey + "="}, rig.store.Writes())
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
