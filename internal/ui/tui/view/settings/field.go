// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package settings

import (
	"strings"

	tea "charm.land/bubbletea/v2"

	"github.com/nicholas-fedor/gofi/internal/ui/tui/canvas"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/keymap"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/layout"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/style"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/widget/form"
)

// fieldEdit is a text setting being edited in its field.
type fieldEdit struct {
	// key is the setting.
	key string
	// input is the field's text and cursor.
	input form.Input
}

// fieldWidth is the width of a text setting's field, from the Desktop section board.
const fieldWidth = 30

// Paste puts pasted text at the cursor of the field being edited.
//
// Parameters:
//   - text: the pasted text.
//
// Returns:
//   - bool: whether a field took the text, which it does only while one is edited.
func (s *State) Paste(text string) bool {
	if s.edit == nil {
		return false
	}

	s.edit.input.Insert(text)

	return true
}

// Type handles a key press while a text setting is edited in its field: enter writes the text,
// unless it is blank or unchanged, esc puts the field back as it was, the cursor keys move the
// cursor, and every other key edits the text. ctrl+c is left to the caller, so it still quits.
//
// Parameters:
//   - key: the key press, as [tea.KeyPressMsg.String] names it.
//   - text: the text the key types, or "".
//
// Returns:
//   - tea.Cmd: the write, or nil.
//   - bool: whether the field took the key, which it does for every key but ctrl+c while it
//     is edited.
func (s *State) Type(key, text string) (tea.Cmd, bool) {
	if s.edit == nil || key == keymap.Quit {
		return nil, false
	}

	switch key {
	case keymap.Enter:
		edit := s.edit

		s.edit = nil

		value := strings.TrimSpace(edit.input.Text())
		if value == "" || value == s.values.text(edit.key) {
			return nil, true
		}

		return s.Write(edit.key, value), true
	case keymap.Esc:
		s.edit = nil

		return nil, true
	default:
		if !s.edit.input.CursorKey(key) {
			s.edit.input.Edit(key, text)
		}

		return nil, true
	}
}

// Typing reports whether a text setting is edited in its field, which then takes the keys.
//
// Returns:
//   - bool: whether a field takes the keys.
func (s *State) Typing() bool {
	return s.edit != nil
}

// fieldValue returns the field of a text setting: the field being edited, or the setting's text.
//
// Parameters:
//   - key: the setting.
//
// Returns:
//   - paneValue: the value.
func (s *State) fieldValue(key string) paneValue {
	value := noValue()

	value.text, value.kind = s.values.text(key), valueField

	if s.edit != nil && s.edit.key == key {
		value.input = &s.edit.input
	}

	return value
}

// startEdit starts editing a text setting in its field, with the cursor after its text.
//
// Parameters:
//   - key: the setting.
func (s *State) startEdit(key string) {
	s.edit = &fieldEdit{key: key, input: form.NewInput(s.values.text(key))}
}

// drawField draws a text setting's field ending before a column: in focus with its caret while
// it is edited, or its text on the input fill. The row below holds the field's hint, so the
// field leaves out the focus line a dialog's field draws there.
//
// Parameters:
//   - cv: the canvas to draw on.
//   - end: the column after the field.
//   - row: the row.
//   - value: the field's value.
//   - pal: the styles to draw with.
//
// Returns:
//   - int: the field's first column.
func drawField(cv *canvas.Canvas, end, row int, value *paneValue, pal *style.Palette) int {
	col := end - fieldWidth
	place := layout.Rect{Col: col, Row: row, Width: fieldWidth, Height: 1}

	input, focused := value.input, value.input != nil
	if !focused {
		shown := form.NewInput(value.text)

		input = &shown
	}

	form.DrawField(cv, &place, &form.Field{Tag: nil, Input: input, Label: "", Focused: focused}, pal)

	if focused {
		cv.Fill(col, row+1, fieldWidth, 1, pal.Base)
	}

	return col
}

// fieldAct returns the act of a text setting's field, which enter starts editing.
//
// Parameters:
//   - key: the setting.
//
// Returns:
//   - *paneAct: the act.
func fieldAct(key string) *paneAct {
	return &paneAct{press: nil, key: key, choices: nil, step: 0, lo: 0, hi: 0, kind: actEdit}
}
