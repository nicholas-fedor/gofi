// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package youtube

import (
	"slices"

	"github.com/nicholas-fedor/gofi/internal/tui/components/form"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/keymap"
)

// Key handles a key press. Tab, shift+tab and the up and down arrows move the focus. Enter
// presses the control in focus. Space checks or unchecks the row in focus. Left, right and space
// change the browser or the profile on its picker. Esc closes the dialog, as Cancel does. Every
// other key edits the field in focus. While a picker's menu is open, it takes every key. Up and
// down, or k and j, move its cursor. Enter and space choose the entry under it and close the menu.
// Esc closes the menu without choosing. Every other key waits for the menu.
//
// Parameters:
//   - key: the key press.
//   - text: the text the key types, or "".
//
// Returns:
//   - Press: whether the press submits the add or the save, and whether the dialog closed.
func (f *Form) Key(key, text string) Press {
	switch {
	case f.menu.open:
		f.menuKey(key)

		return Press{Submit: false, Closed: false}
	case key == keymap.Esc:
		return Press{Submit: false, Closed: true}
	case key == keymap.Enter:
		return f.press()
	case f.moveFocus(key):
		return Press{Submit: false, Closed: false}
	default:
		f.typeKey(key, text)

		return Press{Submit: false, Closed: false}
	}
}

// Paste puts pasted text into the field in focus.
//
// Parameters:
//   - text: the text.
func (f *Form) Paste(text string) {
	field := f.field()
	if field != nil {
		field.Insert(text)
		f.clear()
	}
}

// Scroll moves the cursor of the open picker's menu a step. While no menu is open it does nothing.
//
// Parameters:
//   - key: keymap.Up for a step up, or keymap.Down for a step down.
func (f *Form) Scroll(key string) {
	if f.menu.open {
		f.menuKey(key)
	}
}

// typeKey handles a key press that neither presses nor moves the focus. On a picker it changes
// the browser or the profile. On a row, space checks or unchecks it. In a field it edits the
// field, which clears a refusal.
//
// Parameters:
//   - key: the key press.
//   - text: the text the key types, or "".
func (f *Form) typeKey(key, text string) {
	field := f.field()

	switch {
	case f.focus == browserControl || f.focus == profileControl:
		f.pickStep(key)
	case field == nil:
		if key == keymap.Space {
			f.toggleFocused()
		}
	case !field.CursorKey(key) && field.Edit(key, text):
		f.clear()
	default:
		// The cursor moved, or the key typed nothing.
	}
}

// moveFocus moves the focus for tab, shift+tab and the up and down arrows.
//
// Parameters:
//   - key: the key press.
//
// Returns:
//   - bool: whether the key moved the focus.
func (f *Form) moveFocus(key string) bool {
	order := f.controls()
	ring := form.Focus{At: max(slices.Index(order, f.focus), 0), Count: len(order)}

	if !ring.Move(key) {
		return false
	}

	f.focus = order[ring.At]

	return true
}

// toggleFocused checks or unchecks the row in focus.
//
// Returns:
//   - bool: whether a row had focus.
func (f *Form) toggleFocused() bool {
	if f.focus != cookiesControl && f.focus != googleControl {
		return false
	}

	return f.toggle(f.focus)
}

// press presses the control in focus. A row checks or unchecks itself, and a picker opens its
// menu. An edit's Name and the Client ID move on. Enter in the Client secret field submits the add,
// as Add source does. Cancel closes the dialog.
//
// Returns:
//   - Press: whether the press submits the add or the save, and whether the dialog closed.
func (f *Form) press() Press {
	if f.toggleFocused() {
		return Press{Submit: false, Closed: false}
	}

	switch f.focus {
	case browserControl, profileControl:
		f.openMenu()
	case nameControl, clientIDControl:
		f.moveFocus(keymap.NextFocus)
	case secretControl, addControl:
		return Press{Submit: true, Closed: false}
	case cancelControl:
		return Press{Submit: false, Closed: true}
	default:
		// The rows are pressed above.
	}

	return Press{Submit: false, Closed: false}
}
