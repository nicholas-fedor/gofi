// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package settings

import (
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/internal/ui/theme"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/canvas"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/designtest"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/keymap"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/style"
)

// terminalStop is the Terminal row's place among the Desktop section's lines the cursor stops on.
const terminalStop = 4

// typeKeys hands key presses to the field being edited, each typing the text a printable key
// types, and lands what they lead to.
func (r *sectionRig) typeKeys(t *testing.T, keys ...string) {
	t.Helper()

	for _, key := range keys {
		text := ""
		if len([]rune(key)) == 1 {
			text = key
		}

		cmd, ok := r.state.Type(key, text)
		require.True(t, ok, "the field takes %s", key)
		r.land(t, cmd)
	}
}

// TestFieldEdit covers the Terminal field: enter starts editing it with the cursor after its
// text, the keys type into it and move its cursor, a paste goes in at the cursor, ctrl+c is left
// to the caller, and enter writes the text once, trimmed.
func TestFieldEdit(t *testing.T) {
	t.Parallel()

	rig := newSectionRig(t, "settings-desktop-120x36")
	rig.state.moveTo(terminalStop)

	_, ok := rig.state.Type("x", "x")
	assert.False(t, ok, "nothing is edited before enter")
	assert.False(t, rig.state.Typing())

	rig.press(t, keymap.Enter)
	require.True(t, rig.state.Typing())

	rig.typeKeys(t, "ctrl+u", "k", "o", "n", "s", "o", "l", "e", keymap.Space, "-")
	assert.True(t, rig.state.Paste("e "))

	_, ok = rig.state.Type(keymap.Quit, "")
	assert.False(t, ok, "ctrl+c still quits")

	rig.typeKeys(t, keymap.Home, keymap.Right, keymap.Delete, "O", keymap.Enter)
	assert.False(t, rig.state.Typing())
	assert.Equal(t, "kOnsole -e", rig.state.values.text(terminalKey))
	assert.Equal(t, []string{terminalKey + "=kOnsole -e"}, rig.store.Writes())
}

// TestFieldEditUnchanged covers the ways out of the Terminal field that write nothing: esc puts
// it back, and enter on blank or unchanged text keeps the setting.
func TestFieldEditUnchanged(t *testing.T) {
	t.Parallel()

	// tests lists keys typed after enter starts editing.
	tests := []struct {
		name string
		keys []string
	}{
		{"esc", []string{"x", keymap.Esc}},
		{"blank", []string{"ctrl+u", keymap.Space, keymap.Enter}},
		{"unchanged", []string{"x", keymap.Backspace, keymap.Enter}},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			rig := newSectionRig(t, "settings-desktop-120x36")
			rig.state.moveTo(terminalStop)
			rig.press(t, keymap.Enter)
			rig.typeKeys(t, tt.keys...)

			assert.False(t, rig.state.Typing())
			assert.Equal(t, "xdg-terminal-exec", rig.state.values.text(terminalKey))
			assert.Empty(t, rig.store.Writes())
			assert.False(t, rig.state.Paste("x"), "a paste with nothing edited goes elsewhere")
		})
	}
}

// TestFieldEditMouse covers a click and a step of the wheel, which each put back the field
// being edited.
func TestFieldEditMouse(t *testing.T) {
	t.Parallel()

	rig := newSectionRig(t, "settings-desktop-120x36")
	rig.state.moveTo(terminalStop)

	rig.press(t, keymap.Enter)
	rig.state.Click(LineZone{Stop: 0})
	assert.False(t, rig.state.Typing())

	rig.state.moveTo(terminalStop)
	rig.press(t, keymap.Enter)
	rig.state.Scroll(LineZone{Stop: terminalStop}, keymap.Up)
	assert.False(t, rig.state.Typing())
}

// TestDrawField covers the Terminal field as it draws: its text on the input fill ending at the
// pane's last column, and while it is edited, the caret after its text, with the hint below it
// whole and no focus line.
func TestDrawField(t *testing.T) {
	t.Parallel()

	rig := newSectionRig(t, "settings-desktop-120x36")
	pal := designtest.Palette(t)
	fill := pal.Style(theme.Text, theme.SurfaceAlt, false)

	rows := strings.Split(drawnSettingsBoard(t, rig.state).Render(), "\n")
	assert.Equal(t, designtest.StyleCode(t, fill), designtest.StyleAt(t, rows[15], "xdg-terminal-exec"))

	rig.state.moveTo(terminalStop)
	rig.press(t, keymap.Enter)

	cv := drawnSettingsBoard(t, rig.state)
	plain := strings.Split(cv.Plain(), "\n")
	assert.Contains(t, plain[15], "xdg-terminal-exec"+style.GlyphCaret)
	assert.Contains(t, plain[16], terminalHintCopy)
	assert.NotContains(t, plain[16], style.GlyphUnderline)

	value := rig.state.fieldValue(terminalKey)
	assert.Equal(t, valueField, value.kind)
	assert.NotNil(t, value.input)

	shown := canvas.New(fieldWidth, 1, pal.Base)
	assert.Equal(t, 0, drawField(shown, fieldWidth, 0, &paneValue{
		mark: "", text: "konsole -e", input: nil, pills: nil, buttons: nil, markTone: theme.Text,
		tone: theme.Text, chosen: 0, kind: valueField,
	}, pal))
	assert.Equal(t, " konsole -e", strings.TrimRight(shown.Plain(), " "))
}
