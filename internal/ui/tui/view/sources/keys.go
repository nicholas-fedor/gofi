// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package sources

import (
	tea "charm.land/bubbletea/v2"

	"github.com/nicholas-fedor/gofi/internal/ui/tui/help"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/keymap"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/paging"
)

// helpTitle heads the view's keys in the help overlay.
const helpTitle = "SOURCES"

// Key handles a key press: the keys of the add source menu while it shows, moving between the
// cards, the keys of the focused card, and the keys of the remove dialog while it is open. n opens
// the add source menu. The dialog takes every key but ctrl+c.
//
// Parameters:
//   - key: the key press, as [tea.KeyPressMsg.String] names it.
//
// Returns:
//   - tea.Cmd: the command the key starts, or nil.
//   - bool: whether the key was the view's to handle. Other keys are left to the caller.
func (s *State) Key(key, _ string) (tea.Cmd, bool) {
	if s.MenuOpen() {
		return s.menuKey(key), true
	}

	if s.removing != "" {
		return s.removeKey(key)
	}

	// The page keys go to the first card and the last.
	if paging.Moves(key) {
		count := len(s.deps.Lineup.Sources())

		s.cursor = paging.Moved(s.cursor, count, count, key)

		return nil, true
	}

	return s.cardKey(key)
}

// cardKey handles a key of the focused card, or n, which opens the add source menu.
//
// Parameters:
//   - key: the key press.
//
// Returns:
//   - tea.Cmd: the command the key starts, or nil.
//   - bool: whether the key was the view's to handle.
func (s *State) cardKey(key string) (tea.Cmd, bool) {
	switch key {
	case keymap.New:
		s.OpenMenu()

		return nil, true
	case keymap.Edit:
		return s.pressButton(editButtonCopy), true
	case keymap.Test:
		return s.testFocused(), true
	case keymap.InSearch:
		return s.toggle(), true
	case keymap.Remove:
		s.ask()

		return nil, true
	case keymap.Enter:
		return s.press(), true
	default:
		return nil, false
	}
}

// ask returns the command that hands the caller a message asking it for something.
//
// Parameters:
//   - msg: the message.
//
// Returns:
//   - tea.Cmd: the command, which delivers msg.
func ask(msg tea.Msg) tea.Cmd {
	return func() tea.Msg { return msg }
}

// Help returns the group of keys the help overlay names for the Sources view, in the order its
// key line names them.
//
// Returns:
//   - help.Group: the SOURCES group.
func Help() help.Group {
	return help.Group{Title: helpTitle, Entries: keyEntries()}
}

// keyEntries returns the view keys and what each does, in the order the key line and the help
// overlay name them.
//
// Returns:
//   - []help.Entry: the keys.
func keyEntries() []help.Entry {
	return []help.Entry{
		{Caps: keymap.New, Text: "add", Keys: []string{keymap.New}},
		{Caps: keymap.Edit, Text: "edit", Keys: []string{keymap.Edit}},
		{Caps: keymap.Test, Text: "test", Keys: []string{keymap.Test}},
		{Caps: keymap.InSearch, Text: "in search", Keys: []string{keymap.InSearch}},
		{Caps: keymap.Remove, Text: "remove", Keys: []string{keymap.Remove}},
	}
}
