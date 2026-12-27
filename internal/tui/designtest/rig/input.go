// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package rig

import (
	"strings"
	"time"
	"unicode/utf8"

	tea "charm.land/bubbletea/v2"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/internal/tui/designtest"
)

// Key prefixes that name a key pressed with a modifier.
const (
	// ctrlPrefix names a key pressed with ctrl, such as ctrl+r.
	ctrlPrefix = "ctrl+"
	// shiftPrefix names a key pressed with shift, such as shift+q.
	shiftPrefix = "shift+"
)

// The timing of the clicks the tests make, on the bubble's clock.
const (
	// ClickApart is how long a test waits before a click that pairs with no click before it.
	//
	// The TUI pairs two clicks on one zone as a double-click when they come within 400 ms.
	ClickApart = time.Second
	// ClickQuick is the time between the two clicks of a double-click.
	ClickQuick = 100 * time.Millisecond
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
	"f10":       tea.KeyF10,
	"menu":      tea.KeyMenu,
}

// Click presses and releases the left button at a cell, and runs every command each starts. A click
// pairs with the click before it on the same zone as a double-click unless the test sleeps between
// them.
//
// Parameters:
//   - col: the cell's column.
//   - row: the cell's row.
func (r *Rig) Click(col, row int) {
	r.tb.Helper()

	r.Send(tea.MouseClickMsg{X: col, Y: row, Button: tea.MouseLeft, Mod: 0})
	r.Send(tea.MouseReleaseMsg{X: col, Y: row, Button: tea.MouseLeft, Mod: 0})
}

// ClickAlone clicks a cell a second after the last step. The wait keeps the click from pairing
// with a click before it as a double-click.
//
// Parameters:
//   - col: the cell's column.
//   - row: the cell's row.
func (r *Rig) ClickAlone(col, row int) {
	r.tb.Helper()

	time.Sleep(ClickApart)
	r.Click(col, row)
}

// ClickText clicks the first cell of the first place text shows on the frame, a second after the
// last step.
//
// It fails the test when the text does not show.
//
// Parameters:
//   - text: the text.
func (r *Rig) ClickText(text string) {
	r.tb.Helper()

	r.ClickAlone(r.Cell(text))
}

// DoubleClick clicks a cell twice, 100 ms apart, the first a second after the last step.
//
// Parameters:
//   - col: the cell's column.
//   - row: the cell's row.
func (r *Rig) DoubleClick(col, row int) {
	r.tb.Helper()

	r.ClickAlone(col, row)
	time.Sleep(ClickQuick)
	r.Click(col, row)
}

// Key returns the press of a key by the name [tea.KeyPressMsg.String] gives it, which the press
// reads back as, and fails the test for a name that belongs to no key.
//
// Parameters:
//   - name: the name, such as enter, space, ctrl+r, shift+left, or a.
//
// Returns:
//   - tea.KeyPressMsg: the key press.
func (r *Rig) Key(name string) tea.KeyPressMsg {
	r.tb.Helper()

	press, ok := keyPress(name)
	require.True(r.tb, ok, "%q names no key", name)

	return press
}

// Press presses keys one after another, by the names [tea.KeyPressMsg.String] gives them, and runs
// every command each starts.
//
// A rune is the name of the key that types it. The call below types a text.
//
//	r.Press(strings.Split(text, "")...)
//
// Parameters:
//   - keys: the names, such as enter, ctrl+r, or a.
func (r *Rig) Press(keys ...string) {
	r.tb.Helper()

	for _, key := range keys {
		r.Send(r.Key(key))
	}
}

// Pressed hands the TUI a key and returns the message the command it starts delivers.
//
// The TUI is not handed that message, so nothing the message leads to runs. What the key writes to
// the terminal beside its command is left out, such as a closing menu's request for mouse reports.
//
// Parameters:
//   - key: the key's name.
//
// Returns:
//   - tea.Msg: the message, or nil when the key starts no command or its command delivers none.
//
//nolint:ireturn // A command delivers a message of any type.
func (r *Rig) Pressed(key string) tea.Msg {
	r.tb.Helper()

	cmd := r.Update(r.Key(key))
	if cmd == nil {
		return nil
	}

	return besideWrites(cmd())
}

// RightClick presses and releases the right button at a cell, and runs every command each starts.
//
// Parameters:
//   - col: the cell's column.
//   - row: the cell's row.
func (r *Rig) RightClick(col, row int) {
	r.tb.Helper()

	r.Send(tea.MouseClickMsg{X: col, Y: row, Button: tea.MouseRight, Mod: 0})
	r.Send(tea.MouseReleaseMsg{X: col, Y: row, Button: tea.MouseRight, Mod: 0})
}

// Type hands the TUI the keys that type text, one rune at a time, without running the commands they
// start.
//
// Each key's command is dropped but the last, which a search box starts as the debounce of the full
// text.
//
// Parameters:
//   - text: the text, each rune of which is a key that types one character.
//
// Returns:
//   - tea.Cmd: the command of the last key, or nil for none.
func (r *Rig) Type(text string) tea.Cmd {
	r.tb.Helper()

	var cmd tea.Cmd

	for _, each := range text {
		cmd = r.Update(r.Key(string(each)))
	}

	return cmd
}

// Wheel turns the wheel a step over a cell, and runs every command it starts.
//
// Parameters:
//   - col: the cell's column.
//   - row: the cell's row.
//   - button: the wheel's direction, [tea.MouseWheelUp], or [tea.MouseWheelDown].
func (r *Rig) Wheel(col, row int, button tea.MouseButton) {
	r.tb.Helper()

	r.Send(tea.MouseWheelMsg{X: col, Y: row, Button: button, Mod: 0})
}

// keyPress returns the press of a key by the name [tea.KeyPressMsg.String] gives it, which the
// press reads back as.
//
// Parameters:
//   - name: the name, such as enter, space, ctrl+r, shift+left, or a.
//
// Returns:
//   - tea.KeyPressMsg: the key press.
//   - bool: whether the name is that of a key. A key is one that types one character or a named
//     key, with any of the modifiers.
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

// besideWrites returns the message a command delivered, without what it wrote to the terminal. A
// command that also writes to the terminal delivers a batch of the write and its own message.
//
// Parameters:
//   - msg: the message the command delivered.
//
// Returns:
//   - tea.Msg: the one message beside the writes, nil for writes alone, or the delivered message
//     unchanged for a batch of several messages.
//
//nolint:ireturn // A command delivers a message of any type.
func besideWrites(msg tea.Msg) tea.Msg {
	if _, written := msg.(tea.RawMsg); written {
		return nil
	}

	cmds, several := designtest.Commands(msg)
	if !several {
		return msg
	}

	var delivered []tea.Msg

	for _, each := range cmds {
		if each == nil {
			continue
		}

		got := each()
		if _, written := got.(tea.RawMsg); !written && got != nil {
			delivered = append(delivered, got)
		}
	}

	switch len(delivered) {
	case 0:
		return nil
	case 1:
		return delivered[0]
	default:
		return msg
	}
}
