// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package tui

import (
	"slices"
	"strings"

	"github.com/nicholas-fedor/gofi/internal/secrets"
)

// textField is a one-line text input of a flow dialog: its text, the cursor in it, and whether
// it masks what it holds, as a password field does. It never logs or formats its text, and it
// overwrites the text it drops, so a password typed into it does not linger in memory it
// gave up.
type textField struct {
	// runes holds the text.
	runes []rune
	// cursor is where the next character goes, from 0 before the first rune to len(runes) after
	// the last.
	cursor int
	// masked reports whether the field shows a bullet for each character.
	masked bool
}

// focusRing is the order the controls of a form take focus in, and the control that has it.
type focusRing struct {
	// at is the control in focus.
	at int
	// count is how many controls take focus.
	count int
}

// Keys the form controls take.
const (
	// prevFocusKey moves the focus to the control before, as up does.
	prevFocusKey = "shift+tab"
	// backspaceKey deletes the character before the cursor.
	backspaceKey = "backspace"
	// deleteKey deletes the character under the cursor.
	deleteKey = "delete"
	// homeKey moves the cursor to the start, as ctrl+a does.
	homeKey = "home"
	// endKey moves the cursor to the end, as ctrl+e does.
	endKey = "end"
	// clearKey deletes everything before the cursor.
	clearKey = "ctrl+u"
	// glyphMask stands in for each character of a masked field.
	glyphMask = "•"
	// growth is how many times the text a field's array grows to hold.
	growth = 2
)

// newTextField returns a field holding text, with the cursor after it.
//
// Parameters:
//   - text: the text.
//
// Returns:
//   - textField: the field.
func newTextField(text string) textField {
	runes := []rune(text)

	return textField{runes: runes, cursor: len(runes), masked: false}
}

// newMaskedField returns an empty field that shows a bullet for each character typed.
//
// Returns:
//   - textField: the field.
func newMaskedField() textField {
	return textField{runes: nil, cursor: 0, masked: true}
}

// cursorKey moves the cursor for one key press: left and right by a character, and home and end,
// or ctrl+a and ctrl+e, to either end.
//
// Parameters:
//   - key: the key press, as [tea.KeyPressMsg.String] names it.
//
// Returns:
//   - bool: whether the key moves the cursor.
func (f *textField) cursorKey(key string) bool {
	switch key {
	case leftKey:
		f.cursor = max(f.cursor-1, 0)
	case rightKey:
		f.cursor = min(f.cursor+1, len(f.runes))
	case homeKey, "ctrl+a":
		f.cursor = 0
	case endKey, "ctrl+e":
		f.cursor = len(f.runes)
	default:
		return false
	}

	return true
}

// edit changes the text for one key press: backspace and delete remove a character, ctrl+u
// removes everything before the cursor, and a key that types text inserts it.
//
// Parameters:
//   - key: the key press, as [tea.KeyPressMsg.String] names it.
//   - text: the text the key types, or "".
//
// Returns:
//   - bool: whether the text changed.
func (f *textField) edit(key, text string) bool {
	before := len(f.runes)

	switch key {
	case backspaceKey:
		if f.cursor > 0 {
			f.cursor--

			f.runes = slices.Delete(f.runes, f.cursor, f.cursor+1)
		}
	case deleteKey:
		if f.cursor < len(f.runes) {
			f.runes = slices.Delete(f.runes, f.cursor, f.cursor+1)
		}
	case clearKey:
		f.runes, f.cursor = slices.Delete(f.runes, 0, f.cursor), 0
	case spaceKey:
		f.insert(" ")
	default:
		f.insert(text)
	}

	return len(f.runes) != before
}

// empty reports whether the field holds nothing but spaces.
//
// Returns:
//   - bool: whether the field is empty.
func (f *textField) empty() bool {
	return strings.TrimSpace(string(f.runes)) == ""
}

// insert puts text at the cursor and moves the cursor after it. Control characters, such as
// the line breaks of pasted text, become spaces, since the field holds one line.
//
// Parameters:
//   - text: the text, typed or pasted.
func (f *textField) insert(text string) {
	added := []rune(flatten(text))
	if len(added) == 0 {
		return
	}

	// The text moves to a larger array by hand, so the one it leaves is overwritten.
	if len(f.runes)+len(added) > cap(f.runes) {
		grown := make([]rune, len(f.runes), growth*(len(f.runes)+len(added)))
		copy(grown, f.runes)
		clear(f.runes)

		f.runes = grown
	}

	f.runes = slices.Insert(f.runes, f.cursor, added...)

	f.cursor += len(added)
}

// secret returns the field's text as a secret, which formats as redacted.
//
// Returns:
//   - secrets.Secret: the text.
func (f *textField) secret() secrets.Secret {
	return secrets.New(string(f.runes))
}

// shown returns the field's text as it is drawn: the text, or a bullet for each character of a
// masked field, split at the cursor.
//
// Returns:
//   - before: the text before the cursor.
//   - after: the text from the cursor on.
//
//nolint:nonamedreturns // Same-type returns need names.
func (f *textField) shown() (before, after string) {
	if f.masked {
		return strings.Repeat(glyphMask, f.cursor), strings.Repeat(glyphMask, len(f.runes)-f.cursor)
	}

	return string(f.runes[:f.cursor]), string(f.runes[f.cursor:])
}

// text returns the field's text without the spaces around it.
//
// Returns:
//   - string: the text.
func (f *textField) text() string {
	return strings.TrimSpace(string(f.runes))
}

// wipe overwrites the text and empties the field.
func (f *textField) wipe() {
	clear(f.runes)

	f.runes, f.cursor = nil, 0
}

// move handles the keys that move the focus: tab and down to the next control, and shift+tab
// and up to the one before.
//
// Parameters:
//   - key: the key press.
//
// Returns:
//   - bool: whether the key moved the focus.
func (r *focusRing) move(key string) bool {
	switch key {
	case nextPanelKey, downKey:
		r.next()
	case prevFocusKey, upKey:
		r.prev()
	default:
		return false
	}

	return true
}

// next moves the focus to the next control, from the last one back to the first.
func (r *focusRing) next() {
	r.at = (r.at + 1) % max(r.count, 1)
}

// prev moves the focus to the control before, from the first one round to the last.
func (r *focusRing) prev() {
	r.at = (r.at - 1 + max(r.count, 1)) % max(r.count, 1)
}
