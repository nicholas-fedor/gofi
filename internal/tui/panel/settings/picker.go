// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package settings

import (
	"strings"

	tea "charm.land/bubbletea/v2"

	"github.com/nicholas-fedor/gofi/internal/tui/components/form"
	"github.com/nicholas-fedor/gofi/internal/tui/components/paging"
	"github.com/nicholas-fedor/gofi/internal/tui/components/pane"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/keymap"
)

// clickMenu handles a click on a picker or its open menu. The picker takes the cursor and opens
// its menu, or closes it when open. An entry is chosen, and the box between the entries keeps the
// menu open.
//
// Parameters:
//   - tag: the tag of the zone the click hit.
//
// Returns:
//   - tea.Cmd: the write of an entry chosen, or nil.
//   - bool: whether the click was a picker's or its menu's.
func (s *State) clickMenu(tag any) (tea.Cmd, bool) {
	switch zone := tag.(type) {
	case pane.PickerItemZone:
		if s.menu == nil {
			return nil, false
		}

		return s.pickEntry(zone.Index), true
	case pane.PickerMenuZone:
		return nil, s.menu != nil
	case pane.PickerZone:
		s.clickPicker(zone)

		return nil, true
	default:
		return nil, false
	}
}

// clickPicker moves the cursor to a picker's line and opens its menu, or closes the menu when it
// is open.
//
// Parameters:
//   - zone: the picker.
func (s *State) clickPicker(zone pane.PickerZone) {
	open := s.menu != nil

	s.menu = nil

	act, ok := s.pointLine(zone.Stop)
	if ok && act != nil && act.Kind == pane.ActMenu && !open {
		s.openMenu(act)
	}
}

// menuKey handles a key press while a picker menu is open. The list keys move the cursor. Enter
// chooses, and esc closes the menu. The close and quit keys are left to the caller.
//
// Parameters:
//   - key: the key press.
//
// Returns:
//   - tea.Cmd: the write of an entry chosen, or nil.
//   - bool: whether the menu took the key, which it does for every key but those.
func (s *State) menuKey(key string) (tea.Cmd, bool) {
	switch key {
	case keymap.Quit, keymap.Close, keymap.QuitGofi, keymap.QuitGofiShift:
		return nil, false
	case keymap.Esc:
		s.menu = nil

		return nil, true
	case keymap.Enter:
		return s.pickEntry(s.menu.Cursor), true
	default:
		s.menu.Cursor = paging.Moved(s.menu.Cursor, len(s.menu.Rows), 0, key)

		return nil, true
	}
}

// MenuOf returns the open menu when it is the one of a setting's picker.
//
// Parameters:
//   - key: the setting.
//
// Returns:
//   - *pane.PickerMenu: the menu, or nil when no menu or another picker's is open.
func (s *State) MenuOf(key string) *pane.PickerMenu {
	if s.menu == nil || s.menu.Key != key {
		return nil
	}

	return s.menu
}

// openMenu opens the menu of a picker, with the cursor on the entry of the setting's value.
//
// Parameters:
//   - act: the picker's act, which builds its menu.
func (s *State) openMenu(act *pane.Act) {
	if act.Menu == nil {
		s.menu = nil

		return
	}

	s.menu = act.Menu()
}

// pickEntry takes an entry of the open menu and writes its value. Terminal's Custom command edits
// the command in the row's field instead.
//
// Parameters:
//   - index: the entry.
//
// Returns:
//   - tea.Cmd: the write, or nil for Custom command.
func (s *State) pickEntry(index int) tea.Cmd {
	open := s.menu
	row := open.Rows[min(max(index, 0), len(open.Rows)-1)]

	s.menu = nil

	if row.Custom {
		open.Edit()

		return nil
	}

	return s.Write(open.Key, row.Value)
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

	s.edit.Input.Insert(text)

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

		value := strings.TrimSpace(edit.Input.Text())
		if value == "" || value == s.values.Text(edit.Key) {
			return nil, true
		}

		return s.Write(edit.Key, value), true
	case keymap.Esc:
		s.edit = nil

		return nil, true
	default:
		if !s.edit.Input.CursorKey(key) {
			s.edit.Input.Edit(key, text)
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

// FieldValue returns the field of a text setting, which is the field being edited or the setting's
// text.
//
// Parameters:
//   - key: the setting.
//
// Returns:
//   - pane.Value: the value.
func (s *State) FieldValue(key string) pane.Value {
	value := pane.NoValue()

	value.Text, value.Kind = s.values.Text(key), pane.ValueField

	if s.edit != nil && s.edit.Key == key {
		value.Input = &s.edit.Input
	}

	return value
}

// Editing reports whether a text setting is edited in its field.
//
// Parameters:
//   - key: the setting.
//
// Returns:
//   - bool: whether it is.
func (s *State) Editing(key string) bool {
	return s.edit != nil && s.edit.Key == key
}

// EditWith edits a text setting in its field, with text in place of the setting's own and the
// cursor after it.
//
// Parameters:
//   - key: the setting.
//   - text: the text the field starts with.
func (s *State) EditWith(key, text string) {
	s.startEdit(key)
	s.edit.Input.Wipe()
	s.edit.Input.Insert(text)
}

// startEdit starts editing a text setting in its field, with the cursor after its text.
//
// Parameters:
//   - key: the setting.
func (s *State) startEdit(key string) {
	s.edit = &pane.FieldEdit{Key: key, Input: form.NewInput(s.values.Text(key))}
}
