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
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/keymap"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/style"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/theme"
)

// terminalStop is the Terminal row's place among the Desktop section's lines the cursor stops on.
const terminalStop = 5

// typeKeys hands key presses to the field being edited and lands what they lead to. Each press
// types the text a printable key types.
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
func (r *sectionRig) openCustom(t *testing.T) {
	t.Helper()

	r.state.moveTo(terminalStop)
	r.press(t, keymap.Enter)
	require.NotNil(t, r.state.menu, "enter opens the menu")

	for range len(r.state.menu.rows) {
		_, ok := r.state.typeKey(keymap.Down, "")
		require.True(t, ok)
	}

	_, ok := r.state.typeKey(keymap.Enter, "")
	require.True(t, ok)
	require.NotNil(t, r.state.edit, "Custom command edits the field")
}

// TestFieldEdit covers the Terminal row's command field. Custom command opens it empty. The keys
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

// TestFieldEditUnchanged covers the ways out of the command field that write nothing: esc puts
// it back, and enter on blank text keeps the setting.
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

// TestFieldEditMouse covers a click and a step of the wheel, which each put back the field
// being edited.
func TestFieldEditMouse(t *testing.T) {
	t.Parallel()

	rig := newSectionRig(t, "settings-desktop-120x36")

	rig.openCustom(t)
	rig.state.Click(LineZone{Stop: 0})
	assert.False(t, rig.state.Typing())

	rig.openCustom(t)
	rig.state.Scroll(LineZone{Stop: terminalStop}, keymap.Up)
	assert.False(t, rig.state.Typing())
}

// TestDrawField covers the command field as it draws. In focus, it has the caret after its text
// and the focus line under it, clear of the hint. Otherwise it shows its text on the input fill.
func TestDrawField(t *testing.T) {
	t.Parallel()

	rig := newSectionRig(t, "settings-desktop-120x36")
	pal := designtest.Palette(t)

	rig.openCustom(t)
	rig.typeKeys(t, "f", "o", "o", "t")

	plain := strings.Split(drawnSettingsBoard(t, rig.state).Plain(), "\n")
	assert.Contains(t, plain[18], "foot"+style.GlyphCaret)
	assert.Contains(t, plain[19], terminalHintCopy+strings.Repeat(style.GlyphUnderline, pickerWidth))

	value := rig.state.pickerValue()
	assert.Equal(t, valueField, value.kind)
	assert.NotNil(t, value.input)

	shown := canvas.New(pickerWidth, 1, pal.Base)
	assert.Equal(t, 0, drawField(shown, pickerWidth, 0, &paneValue{
		mark: "", text: "konsole -e", input: nil, menu: nil, pills: nil, buttons: nil, markTone: theme.Text,
		tone: theme.Text, chosen: 0, kind: valueField,
	}, pal))
	assert.Equal(t, " konsole -e", strings.TrimRight(shown.Plain(), " "))
}
