// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package sources

import (
	tea "charm.land/bubbletea/v2"

	"github.com/nicholas-fedor/gofi/internal/ui/tui/help"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/keymap"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/paging"
)

// Keys of the Sources view, from the keymap board.
const (
	// addSourceKey opens the add source menu, and closes it while it is open.
	addSourceKey = "n"
	// editSourceKey opens the edit dialog of the focused source.
	editSourceKey = "e"
	// testSourceKey tests the focused source.
	testSourceKey = "t"
	// inSearchKey puts the focused source in search, or leaves it out.
	inSearchKey = "i"
	// removeSourceKey asks to remove the focused source.
	removeSourceKey = "x"
	// helpTitle heads the view's keys in the help overlay.
	helpTitle = "SOURCES"
)

// Key handles a key press: moving between the cards, the keys of the focused card, and the keys
// of the remove dialog while it is open. The dialog takes every key but ctrl+c.
//
// Parameters:
//   - key: the key press, as [tea.KeyPressMsg.String] names it.
//
// Returns:
//   - tea.Cmd: the command the key starts, or nil.
//   - bool: whether the key was the view's to handle. Other keys are left to the caller.
func (s *State) Key(key string) (tea.Cmd, bool) {
	if s.removing != "" {
		return s.removeKey(key)
	}

	// The page keys go to the first card and the last.
	if paging.Moves(key) {
		count := len(s.deps.Sources())

		s.cursor = paging.Moved(s.cursor, count, count, key)

		return nil, true
	}

	switch key {
	case addSourceKey:
		return ask(AddAskMsg{}), true
	case editSourceKey:
		return s.pressButton(editButtonCopy), true
	case testSourceKey:
		return s.testFocused(), true
	case inSearchKey:
		return s.toggle(), true
	case removeSourceKey:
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
		{Caps: addSourceKey, Text: "add", Keys: []string{addSourceKey}},
		{Caps: editSourceKey, Text: "edit", Keys: []string{editSourceKey}},
		{Caps: testSourceKey, Text: "test", Keys: []string{testSourceKey}},
		{Caps: inSearchKey, Text: "in search", Keys: []string{inSearchKey}},
		{Caps: removeSourceKey, Text: "remove", Keys: []string{removeSourceKey}},
	}
}
