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
// browser on the picker, and esc closes the dialog, as Cancel does. Every other key edits the
// field in focus.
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

// typeKey handles a key press that neither presses nor moves the focus: on the browser picker it
// changes the browser, on a choice space chooses it, and in a field it edits the field, which
// clears a refusal.
//
// Parameters:
//   - key: the key press.
//   - text: the text the key types, or "".
func (d *youtubeDialog) typeKey(key, text string) {
	field := d.field()

	switch {
	case !d.showsCode() && d.focus == youtubeBrowserControl:
		d.pickBrowser(key)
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

// pickBrowser changes the browser for a key press on the picker: left to the one before, and
// right or space to the next, round at either end.
//
// Parameters:
//   - key: the key press.
func (d *youtubeDialog) pickBrowser(key string) {
	count := len(d.browsers)

	switch key {
	case leftKey:
		d.browser = (d.browser - 1 + count) % count
	case rightKey, spaceKey:
		d.browser = (d.browser + 1) % count
	default:
		return
	}

	d.status = flowStatus{text: "", tone: toneNone}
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
// first field, or to Add source for no account, the picker and the Client ID move on, the
// Profile and Client secret fields add the source, as Add source does, and Cancel closes the
// dialog. While the code shows, Copy link copies Google's device page to the clipboard and Cancel
// closes the dialog.
//
// Returns:
//   - tea.Cmd: the add, the start or the copy, or nil.
//   - bool: whether the dialog closed.
func (d *youtubeDialog) press() (tea.Cmd, bool) {
	if d.showsCode() {
		switch {
		case d.focus == youtubeCodeCancelControl:
			return nil, true
		case d.link != nil:
			return tea.SetClipboard(httpsScheme + d.link.Page()), false
		default:
			return nil, false
		}
	}

	if d.chooseFocused() {
		d.focus = map[youtube.Mode]int{
			youtube.ModeNone: youtubeAddControl, youtube.ModeCookies: youtubeBrowserControl,
			youtube.ModeGoogle: youtubeClientIDControl,
		}[d.mode]

		return nil, false
	}

	switch d.focus {
	case youtubeBrowserControl, youtubeClientIDControl:
		d.moveFocus(nextPanelKey)
	case youtubeProfileControl, youtubeSecretControl, youtubeAddControl:
		return d.add(), false
	case youtubeCancelControl:
		return nil, true
	default:
		// The choices are pressed above.
	}

	return nil, false
}
