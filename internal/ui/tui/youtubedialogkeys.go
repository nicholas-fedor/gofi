// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package tui

import (
	"slices"

	tea "charm.land/bubbletea/v2"

	"github.com/nicholas-fedor/gofi/internal/sources/youtube"
)

// key handles a key press: tab, shift+tab and the up and down arrows move the focus, enter
// presses the control in focus, space chooses the way in focus, left, right and space change the
// browser or the profile on its picker, and esc closes the dialog, as Cancel does. Every other key
// edits the field in focus. While a picker's menu is open, it takes every key, as menuKey says.
//
// Parameters:
//   - key: the key press.
//   - text: the text the key types, or "".
//
// Returns:
//   - tea.Cmd: the add, the start or the copy, or nil.
//   - bool: whether the dialog closed.
func (d *youtubeDialog) key(key, text string) (tea.Cmd, bool) {
	switch {
	case d.menu.open && !d.showsCode():
		d.menuKey(key)

		return nil, false
	case key == escKey:
		return nil, true
	case key == enterKey:
		return d.press()
	case d.moveFocus(key):
		return nil, false
	default:
		d.typeKey(key, text)

		return nil, false
	}
}

// typeKey handles a key press that neither presses nor moves the focus: on a picker it changes
// the browser or the profile, on a choice space chooses it, and in a field it edits the field,
// which clears a refusal.
//
// Parameters:
//   - key: the key press.
//   - text: the text the key types, or "".
func (d *youtubeDialog) typeKey(key, text string) {
	field := d.field()

	switch {
	case !d.showsCode() && (d.focus == youtubeBrowserControl || d.focus == youtubeProfileControl):
		d.pickStep(key)
	case field == nil:
		if key == spaceKey {
			d.chooseFocused()
		}
	case !field.cursorKey(key) && field.edit(key, text):
		d.status = flowStatus{text: "", tone: toneNone}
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
func (d *youtubeDialog) moveFocus(key string) bool {
	order := d.controls()
	ring := focusRing{at: max(slices.Index(order, d.focus), 0), count: len(order)}

	if !ring.move(key) {
		return false
	}

	d.focus = order[ring.at]

	return true
}

// chooseFocused chooses the way whose choice has focus.
//
// Returns:
//   - bool: whether a choice had focus.
func (d *youtubeDialog) chooseFocused() bool {
	if d.showsCode() {
		return false
	}

	switch d.focus {
	case youtubeNoneControl:
		d.choose(youtube.ModeNone)
	case youtubeCookiesControl:
		d.choose(youtube.ModeCookies)
	case youtubeGoogleControl:
		d.choose(youtube.ModeGoogle)
	default:
		return false
	}

	return true
}

// paste puts pasted text into the field in focus.
//
// Parameters:
//   - text: the text.
//
// Returns:
//   - tea.Cmd: nil.
func (d *youtubeDialog) paste(text string) tea.Cmd {
	field := d.field()
	if field != nil {
		field.insert(text)

		d.status = flowStatus{text: "", tone: toneNone}
	}

	return nil
}

// press presses the control in focus. On the form, a choice chooses its way and moves to its
// first field, or to Add source for no account, a picker opens its menu, an edit's Name and the
// Client ID move on, the Client secret field adds the source, as Add source does, and Cancel
// closes the dialog. While the code shows, it presses as pressCode does.
//
// Returns:
//   - tea.Cmd: the add, the start or the copy, or nil.
//   - bool: whether the dialog closed.
func (d *youtubeDialog) press() (tea.Cmd, bool) {
	if d.showsCode() {
		return d.pressCode()
	}

	if d.chooseFocused() {
		d.focus = map[youtube.Mode]int{
			youtube.ModeNone: youtubeAddControl, youtube.ModeCookies: youtubeBrowserControl,
			youtube.ModeGoogle: youtubeClientIDControl, youtube.ModeBoth: youtubeClientIDControl,
		}[d.mode]

		return nil, false
	}

	switch d.focus {
	case youtubeBrowserControl, youtubeProfileControl:
		d.openMenu()
	case youtubeNameControl, youtubeClientIDControl:
		d.moveFocus(nextPanelKey)
	case youtubeSecretControl, youtubeAddControl:
		return d.add(), false
	case youtubeCancelControl:
		return nil, true
	default:
		// The choices are pressed above.
	}

	return nil, false
}

// pressCode presses the control in focus while the code shows: Copy link copies Google's device
// page to the clipboard, and Cancel closes the dialog.
//
// Returns:
//   - tea.Cmd: the copy, or nil.
//   - bool: whether the dialog closed.
func (d *youtubeDialog) pressCode() (tea.Cmd, bool) {
	switch {
	case d.focus == youtubeCodeCancelControl:
		return nil, true
	case d.link != nil:
		return tea.SetClipboard(httpsScheme + d.link.Page()), false
	default:
		return nil, false
	}
}
