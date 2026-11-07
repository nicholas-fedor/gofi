// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package account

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
//   - formPress: whether the press asks for the add or the save, and whether the dialog closed.
func (f *youTubeForm) Key(key, text string) formPress {
	switch {
	case f.menu.open:
		f.menuKey(key)

		return formPress{submit: false, closed: false}
	case key == keymap.Esc:
		return formPress{submit: false, closed: true}
	case key == keymap.Enter:
		return f.press()
	case f.moveFocus(key):
		return formPress{submit: false, closed: false}
	default:
		f.typeKey(key, text)

		return formPress{submit: false, closed: false}
	}
}

// Click focuses the control at a place in the focus order and presses it when it is a button or
// a row, as enter does. So a click on a row checks or unchecks it. A click on a field of an
// unchecked row checks the row, and a click on a picker opens its menu. A click on an entry of the
// open menu chooses it. A click elsewhere closes the menu.
//
// Parameters:
//   - at: the control's place in the focus order.
//
// Returns:
//   - formPress: whether the click asks for the add or the save, and whether the dialog closed.
func (f *youTubeForm) Click(at int) formPress {
	if f.clickMenu(at) {
		return formPress{submit: false, closed: false}
	}

	switch at {
	case browserControl, profileControl:
		f.check(at)

		f.focus = at
		f.openMenu()

		return formPress{submit: false, closed: false}
	case clientIDControl, secretControl:
		f.check(at)
	case nameControl:
		// The name is a field, which a click focuses.
	case cookiesControl, googleControl, cancelControl, addControl:
		f.focus = at

		return f.press()
	default:
		return formPress{submit: false, closed: false}
	}

	f.focus = at

	return formPress{submit: false, closed: false}
}

// Paste puts pasted text into the field in focus.
//
// Parameters:
//   - text: the text.
func (f *youTubeForm) Paste(text string) {
	field := f.field()
	if field != nil {
		field.Insert(text)
		f.clear()
	}
}

// typeKey handles a key press that neither presses nor moves the focus. On a picker it changes
// the browser or the profile. On a row, space checks or unchecks it. In a field it edits the
// field, which clears a refusal.
//
// Parameters:
//   - key: the key press.
//   - text: the text the key types, or "".
func (f *youTubeForm) typeKey(key, text string) {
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
func (f *youTubeForm) moveFocus(key string) bool {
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
func (f *youTubeForm) toggleFocused() bool {
	if f.focus != cookiesControl && f.focus != googleControl {
		return false
	}

	return f.toggle(f.focus)
}

// press presses the control in focus. A row checks or unchecks itself, and a picker opens its
// menu. An edit's Name and the Client ID move on. The Client secret field asks for the add, as Add
// source does. Cancel closes the dialog.
//
// Returns:
//   - formPress: whether the press asks for the add or the save, and whether the dialog closed.
func (f *youTubeForm) press() formPress {
	if f.toggleFocused() {
		return formPress{submit: false, closed: false}
	}

	switch f.focus {
	case browserControl, profileControl:
		f.openMenu()
	case nameControl, clientIDControl:
		f.moveFocus(keymap.NextFocus)
	case secretControl, addControl:
		return formPress{submit: true, closed: false}
	case cancelControl:
		return formPress{submit: false, closed: true}
	default:
		// The rows are pressed above.
	}

	return formPress{submit: false, closed: false}
}
