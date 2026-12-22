// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package desktop

import (
	"errors"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/internal/desktop/terminal"
	"github.com/nicholas-fedor/gofi/internal/settings"
	"github.com/nicholas-fedor/gofi/internal/tui/components/pane"
)

// noTerminals finds no terminal.
type noTerminals struct{}

// errNoTerminal is the failure of a finder that finds no terminal.
var errNoTerminal = errors.New("terminal not found")

// Default finds none.
//
// Returns:
//   - terminal.Entry: always the zero Entry.
//   - error: always the failure.
func (noTerminals) Default() (terminal.Entry, error) { return terminal.Entry{}, errNoTerminal }

// Terminals lists none.
//
// Returns:
//   - []terminal.Entry: always nil.
func (noTerminals) Terminals() []terminal.Entry { return nil }

// TestPickerText covers what the closed picker reads:
//   - System default and the preferred terminal.
//   - System default alone before the terminals are read.
//   - the chosen terminal's name.
//   - an ID no installed terminal has.
//   - a command.
func TestPickerText(t *testing.T) {
	t.Parallel()

	state, host := boardSection(t)
	assert.Equal(t, "System default · Konsole", state.pickerText())

	for choice, want := range map[string]string{
		"kitty.desktop": "kitty", "gone.desktop": "gone.desktop", "foot --app-id gofi": "foot --app-id gofi",
	} {
		host.Write(settings.TerminalKey, choice)
		assert.Equal(t, want, state.pickerText())
	}

	state.terminals = terminalChoices{preferred: "", found: nil, asked: true}
	host.Write(settings.TerminalKey, "")
	assert.Equal(t, "System default", state.pickerText())
}

// TestPickerValue covers the Terminal row's value.
//
// It is the picker, with its menu while it is open, and the field while a command is edited.
func TestPickerValue(t *testing.T) {
	t.Parallel()

	state, host := boardSection(t)

	picker := state.pickerValue()
	assert.Equal(t, pane.ValuePicker, picker.Kind)
	assert.Equal(t, pane.PickerWidth, picker.Width)
	assert.Nil(t, picker.Menu)

	host.Menu = state.terminalMenu()
	assert.Same(t, host.Menu, state.pickerValue().Menu)

	host.EditWith(settings.TerminalKey, "foot")

	field := state.pickerValue()
	assert.Equal(t, pane.ValueField, field.Kind)
	require.NotNil(t, field.Input)
	assert.Equal(t, "foot", field.Input.Text())
}

// TestTerminalMenu covers the Terminal menu.
//
// It lists System default with the preferred terminal and the installed terminals. Custom command
// comes last, set apart by a rule. The cursor starts on the choice held, which is System default, a
// terminal, or Custom command for a command.
func TestTerminalMenu(t *testing.T) {
	t.Parallel()

	state, host := boardSection(t)

	menu := state.terminalMenu()
	assert.Equal(t, 0, menu.Cursor, "the cursor starts on the choice held")
	assert.Equal(t, 0, menu.Chosen)
	assert.Len(t, menu.Rows, 7)
	assert.Equal(t, "System default · Konsole", menu.Rows[0].Name)
	assert.True(t, menu.Ruled)
	assert.True(t, menu.Rows[6].Custom)
	assert.Equal(t, settings.TerminalKey, menu.Key)

	host.Write(settings.TerminalKey, "kitty.desktop")

	menu = state.terminalMenu()
	assert.Equal(t, 3, menu.Cursor, "the cursor starts on kitty")
	assert.Equal(t, 3, menu.Chosen)

	host.Write(settings.TerminalKey, "foot --app-id gofi")
	assert.Equal(t, 6, state.terminalMenu().Cursor, "the cursor starts on Custom command")
}

// TestCustomCommand covers Custom command, which edits the command held in the row's field, or
// starts it empty when a terminal or none is held.
func TestCustomCommand(t *testing.T) {
	t.Parallel()

	state, host := boardSection(t)
	host.Write(settings.TerminalKey, "foot --app-id gofi")

	state.terminalMenu().Edit()
	require.NotNil(t, host.Edit)
	assert.Equal(t, settings.TerminalKey, host.Edit.Key)
	assert.Equal(t, "foot --app-id gofi", host.Edit.Input.Text())

	host.Write(settings.TerminalKey, "kitty.desktop")
	state.terminalMenu().Edit()
	assert.Empty(t, host.Edit.Input.Text(), "a terminal held is no command")
}

// TestLoadTerminals covers reading the terminals. They are read once, and not at all without a
// finder. The menu has System default alone when no terminal is found.
func TestLoadTerminals(t *testing.T) {
	t.Parallel()

	state, _ := boardSection(t)
	assert.Nil(t, state.loadTerminals(), "the terminals are read once")

	state.terminals.asked = false
	state.deps.Terminals = nil
	assert.Nil(t, state.loadTerminals(), "without a finder there is nothing to read")

	state.deps.Terminals = noTerminals{}
	state.Update(state.loadTerminals()())
	assert.Equal(t, "System default", state.pickerText())
	assert.Len(t, state.terminalMenu().Rows, 2, "System default and Custom command")
}
