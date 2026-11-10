// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package settings

import (
	"strings"

	tea "charm.land/bubbletea/v2"

	"github.com/nicholas-fedor/gofi/internal/tui/components/form"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/canvas"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/keymap"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/layout"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/style"
)

// fieldEdit is a text setting being edited in its field.
type fieldEdit struct {
	// key is the setting.
	key string
	// input is the field's text and cursor.
	input form.Input
}

// paste puts pasted text at the cursor of the field being edited.
//
// Parameters:
//   - text: the pasted text.
//
// Returns:
//   - bool: whether a field took the text, which it does only while one is edited.
func (s *State) paste(text string) bool {
	if s.edit == nil {
		return false
	}

	s.edit.input.Insert(text)

	return true
}

// typeKey handles a key press while a text setting is edited in its field. Enter writes the text
// unless it is blank or unchanged. Esc puts the field back as it was. The cursor keys move the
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
func (s *State) typeKey(key, text string) (tea.Cmd, bool) {
	if s.menu != nil {
		return s.menuKey(key)
	}

	if s.edit == nil || key == keymap.Quit {
		return nil, false
	}

	switch key {
	case keymap.Enter:
		edit := s.edit

		s.edit = nil

		value := strings.TrimSpace(edit.input.Text())
		if value == "" || value == s.values.Text(edit.key) {
			return nil, true
		}

		return s.write(edit.key, value), true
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

// Typing reports whether a text setting is edited in its field or the Terminal menu is open.
// Either one then takes the keys.
//
// Returns:
//   - bool: whether a field takes the keys.
func (s *State) Typing() bool {
	return s.edit != nil || s.menu != nil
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

	value.text, value.kind = s.values.Text(key), valueField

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
	s.edit = &fieldEdit{key: key, input: form.NewInput(s.values.Text(key))}
}

// drawField draws a text setting's field ending before a column: in focus with its caret and the
// focus line on the row below while it is edited, or its text on the input fill. The field is as
// wide as the picker it stands in for, so the focus line ends the hint's row clear of the hint.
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
	col := end - pickerWidth
	place := layout.Rect{Col: col, Row: row, Width: pickerWidth, Height: 1}

	input, focused := value.input, value.input != nil
	if !focused {
		shown := form.NewInput(value.text)

		input = &shown
	}

	form.DrawField(cv, &place, &form.Field{Tag: nil, Input: input, Label: "", Focused: focused}, pal)

	return col
}

// menuAct returns the act of a picker, which enter opens.
//
// Parameters:
//   - key: the setting.
//
// Returns:
//   - *paneAct: the act.
func menuAct(key string) *paneAct {
	return &paneAct{press: nil, key: key, choices: nil, step: 0, lo: 0, hi: 0, kind: actMenu}
}
