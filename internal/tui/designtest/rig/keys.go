// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package rig

import (
	"strings"
	"unicode/utf8"

	tea "charm.land/bubbletea/v2"
)

// Key prefixes that name a key pressed with a modifier.
const (
	// ctrlPrefix names a key pressed with ctrl, such as ctrl+r.
	ctrlPrefix = "ctrl+"
	// shiftPrefix names a key pressed with shift, such as shift+q.
	shiftPrefix = "shift+"
)

// named are the codes of the keys that type no text, by the names [tea.KeyPressMsg.String] gives
// them.
var named = map[string]rune{
	"enter":     tea.KeyEnter,
	"esc":       tea.KeyEscape,
	"tab":       tea.KeyTab,
	"backspace": tea.KeyBackspace,
	"delete":    tea.KeyDelete,
	"up":        tea.KeyUp,
	"down":      tea.KeyDown,
	"left":      tea.KeyLeft,
	"right":     tea.KeyRight,
	"home":      tea.KeyHome,
	"end":       tea.KeyEnd,
	"pgup":      tea.KeyPgUp,
	"pgdown":    tea.KeyPgDown,
}

// keyPress returns the press of a key by the name [tea.KeyPressMsg.String] gives it, so the press
// reads back as that name.
//
// Parameters:
//   - name: the name, such as enter, space, ctrl+r, shift+left or a.
//
// Returns:
//   - tea.KeyPressMsg: the key press.
//   - bool: whether the name names a key: a key that types one character, or a named key with
//     any of the modifiers.
func keyPress(name string) (tea.KeyPressMsg, bool) {
	switch {
	case name == "space":
		space := tea.KeyPressMsg{Code: tea.KeySpace, Text: " ", Mod: 0, ShiftedCode: 0, BaseCode: 0, IsRepeat: false}

		return space, true
	case strings.HasPrefix(name, ctrlPrefix):
		press, ok := keyPress(strings.TrimPrefix(name, ctrlPrefix))

		press.Mod, press.Text = press.Mod|tea.ModCtrl, ""

		return press, ok
	case strings.HasPrefix(name, shiftPrefix):
		press, ok := keyPress(strings.TrimPrefix(name, shiftPrefix))

		press.Mod, press.Text = press.Mod|tea.ModShift, ""

		return press, ok
	}

	if code, ok := named[name]; ok {
		return tea.KeyPressMsg{Code: code, Text: "", Mod: 0, ShiftedCode: 0, BaseCode: 0, IsRepeat: false}, true
	}

	code, size := utf8.DecodeRuneInString(name)
	if name == "" || size != len(name) {
		return tea.KeyPressMsg{Code: 0, Text: "", Mod: 0, ShiftedCode: 0, BaseCode: 0, IsRepeat: false}, false
	}

	return tea.KeyPressMsg{Code: code, Text: name, Mod: 0, ShiftedCode: 0, BaseCode: 0, IsRepeat: false}, true
}
