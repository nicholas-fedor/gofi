// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package settings

import (
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/internal/settings"
	"github.com/nicholas-fedor/gofi/internal/tui/components/pane"
	"github.com/nicholas-fedor/gofi/internal/tui/designtest"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/keymap"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/style"
)

// TestClickPicker covers the mouse on the Terminal picker.
//
// The Desktop board marks the picker. A click on it moves the cursor there and opens the menu. A
// click inside the menu's box between entries keeps it open, and a second click on the picker
// closes it.
func TestClickPicker(t *testing.T) {
	t.Parallel()

	rig := newSectionRig(t, "settings-desktop-120x36")

	var picker any

	for _, zone := range drawnSettingsBoard(t, rig.state).Zones() {
		if _, ok := zone.Tag.(pane.PickerZone); ok {
			picker = zone.Tag
		}
	}

	require.Equal(t, pane.PickerZone{Stop: terminalStop}, picker)

	rig.click(t, picker)
	require.NotNil(t, rig.state.menu, "a click opens the menu")
	assert.Equal(t, terminalStop, rig.state.stop())

	rig.click(t, pane.PickerMenuZone{})
	assert.NotNil(t, rig.state.menu, "a click inside the menu keeps it open")

	rig.click(t, picker)
	assert.Nil(t, rig.state.menu, "a second click closes the menu")
	assert.Empty(t, rig.store.Writes())
}

// terminalStop is the Terminal row's place among the Desktop section's lines the cursor stops on.
const terminalStop = 5

// typeKeys hands key presses to the field being edited and lands what they lead to, each press
// typing the text a printable key types.
//
// Parameters:
//   - t: the test.
//   - keys: the keys' names.
func (r *sectionRig) typeKeys(t *testing.T, keys ...string) {
	t.Helper()

	for _, key := range keys {
		text := ""
		if len([]rune(key)) == 1 {
			text = key
		}

		cmd, ok := r.state.typeKey(key, text)
		require.True(t, ok, "the field takes %s", key)
		r.land(t, cmd)
	}
}

// openCustom opens the Terminal menu and chooses Custom command, which edits the command in the
// row's field.
//
// Parameters:
//   - t: the test.
func (r *sectionRig) openCustom(t *testing.T) {
	t.Helper()

	r.state.moveTo(terminalStop)
	r.press(t, keymap.Enter)
	require.NotNil(t, r.state.menu, "enter opens the menu")

	for range len(r.state.menu.Rows) {
		_, ok := r.state.typeKey(keymap.Down, "")
		require.True(t, ok)
	}

	_, ok := r.state.typeKey(keymap.Enter, "")
	require.True(t, ok)
	require.NotNil(t, r.state.edit, "Custom command edits the field")
}

// TestFieldEdit covers the Terminal row's command field, which Custom command opens empty. The keys
// type into it and move its cursor, and a paste goes in at the cursor. ctrl+c is left to the
// caller, and enter writes the text once, trimmed.
func TestFieldEdit(t *testing.T) {
	t.Parallel()

	rig := newSectionRig(t, "settings-desktop-120x36")
	rig.state.moveTo(terminalStop)

	_, ok := rig.state.typeKey("x", "x")
	assert.False(t, ok, "nothing takes the keys before enter")
	assert.False(t, rig.state.Typing())

	rig.openCustom(t)
	require.True(t, rig.state.Typing())

	rig.typeKeys(t, "k", "o", "n", "s", "o", "l", "e", keymap.Space, "-")
	assert.True(t, rig.state.paste("e "))

	_, ok = rig.state.typeKey(keymap.Quit, "")
	assert.False(t, ok, "ctrl+c still quits")

	rig.typeKeys(t, keymap.Home, keymap.Right, keymap.Delete, "O", keymap.Enter)
	assert.False(t, rig.state.Typing())
	assert.Equal(t, "kOnsole -e", rig.state.values.Text(settings.TerminalKey))
	assert.Equal(t, []string{settings.TerminalKey + "=kOnsole -e"}, rig.store.Writes())
}

// TestFieldEditUnchanged covers the ways out of the command field that write nothing. esc puts it
// back, and enter on blank text keeps the setting.
func TestFieldEditUnchanged(t *testing.T) {
	t.Parallel()

	for _, keys := range [][]string{{"x", keymap.Esc}, {keymap.Space, keymap.Enter}} {
		rig := newSectionRig(t, "settings-desktop-120x36")
		rig.openCustom(t)
		rig.typeKeys(t, keys...)

		assert.False(t, rig.state.Typing())
		assert.Empty(t, rig.state.values.Text(settings.TerminalKey))
		assert.Empty(t, rig.store.Writes())
		assert.False(t, rig.state.paste("x"), "a paste with nothing edited goes elsewhere")
	}
}

// TestFieldEditMouse covers a click and a step of the wheel, each of which puts back the field
// being edited.
func TestFieldEditMouse(t *testing.T) {
	t.Parallel()

	rig := newSectionRig(t, "settings-desktop-120x36")

	rig.openCustom(t)
	rig.state.Click(pane.LineZone{Stop: 0})
	assert.False(t, rig.state.Typing())

	rig.openCustom(t)
	rig.state.Scroll(pane.LineZone{Stop: terminalStop}, keymap.Up)
	assert.False(t, rig.state.Typing())
}

// TestFieldDraws covers the Terminal row's command field as the Desktop section draws it while it
// is edited.
//
// The caret follows its text, and the focus line is under it, clear of the hint.
func TestFieldDraws(t *testing.T) {
	t.Parallel()

	rig := newSectionRig(t, "settings-desktop-120x36")

	rig.openCustom(t)
	rig.typeKeys(t, "f", "o", "o", "t")

	plain := strings.Split(designtest.CaretPlain(drawnSettingsBoard(t, rig.state)), "\n")
	assert.Contains(t, plain[18], "foot"+designtest.CaretMark)
	assert.Contains(t, plain[19],
		"Opens gofi from the tray icon and the widget."+strings.Repeat(style.GlyphUnderline, pane.PickerWidth))

	lines := rig.state.lines()
	value := lines[pane.Stops(lines)[terminalStop]].Value
	assert.Equal(t, pane.ValueField, value.Kind)
	assert.NotNil(t, value.Input)
}

// TestTerminalMenu covers the Terminal menu.
//
// Enter opens it on the choice held, and the list keys move in it. Enter writes the terminal
// chosen, and System default writes nothing in its place. Esc closes it, and the close and quit
// keys are left to the caller. A click chooses an entry, and a click elsewhere closes the menu.
func TestTerminalMenu(t *testing.T) {
	t.Parallel()

	rig := newSectionRig(t, "settings-desktop-120x36")
	rig.state.moveTo(terminalStop)
	rig.press(t, keymap.Enter)

	require.NotNil(t, rig.state.menu)
	assert.Equal(t, 0, rig.state.menu.Cursor, "the cursor starts on the choice held")
	assert.Len(t, rig.state.menu.Rows, 7)

	for _, key := range []string{keymap.Quit, keymap.Close, keymap.QuitGofi} {
		_, ok := rig.state.typeKey(key, "")
		assert.False(t, ok, key)
	}

	rig.typeKeys(t, keymap.Down, keymap.Down, keymap.Down, keymap.Up, keymap.Down, keymap.Enter)
	assert.Nil(t, rig.state.menu)
	assert.Equal(t, "kitty.desktop", rig.state.values.Text(settings.TerminalKey))

	rig.press(t, keymap.Enter)
	assert.Equal(t, 3, rig.state.menu.Cursor, "the cursor starts on kitty")
	assert.Equal(t, 3, rig.state.menu.Chosen)

	rig.typeKeys(t, keymap.Esc)
	assert.Nil(t, rig.state.menu)

	rig.press(t, keymap.Enter)
	rig.land(t, mustClick(t, rig, pane.PickerItemZone{Index: 0}))
	assert.Empty(t, rig.state.values.Text(settings.TerminalKey))

	rig.press(t, keymap.Enter)
	rig.state.Click(pane.LineZone{Stop: 0})
	assert.Nil(t, rig.state.menu, "a click elsewhere closes the menu")

	assert.Equal(t, []string{settings.TerminalKey + "=kitty.desktop", settings.TerminalKey + "="}, rig.store.Writes())
}

// mustClick clicks a zone of the view, which must take it, and returns what the click starts.
//
// Parameters:
//   - t: the test.
//   - rig: the rig.
//   - tag: the zone's tag.
//
// Returns:
//   - tea.Cmd: the command, or nil.
func mustClick(t *testing.T, rig *sectionRig, tag any) tea.Cmd {
	t.Helper()

	cmd, ok := rig.state.Click(tag)
	require.True(t, ok)

	return cmd
}
