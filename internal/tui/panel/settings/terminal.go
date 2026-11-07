// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package settings

import (
	"context"
	"strings"

	tea "charm.land/bubbletea/v2"

	"github.com/nicholas-fedor/gofi/internal/desktop/terminal"
	"github.com/nicholas-fedor/gofi/internal/settings"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/style"
)

// TerminalFinder finds the terminals the Terminal picker offers.
type TerminalFinder interface {
	// Default returns the terminal the user prefers.
	Default() (terminal.Entry, error)
	// Terminals returns the installed terminals, as a list to choose from.
	Terminals() []terminal.Entry
}

// TerminalsMsg delivers the terminals the Terminal picker offers.
type TerminalsMsg struct {
	// preferred is the name of the terminal the user prefers, or "" when none is found.
	preferred string
	// found are the installed terminals.
	found []terminalOption
}

// terminalOption is a terminal the picker offers: its desktop entry ID and its name.
type terminalOption struct {
	// id is the entry ID desktop.terminal holds for it.
	id string
	// name is the terminal's name.
	name string
}

// terminalChoices are the terminals the picker offers, once read.
type terminalChoices struct {
	// preferred is the name of the terminal the user prefers, or "".
	preferred string
	// found are the installed terminals.
	found []terminalOption
	// asked reports whether the read was started.
	asked bool
}

// The Terminal picker and its menu, from the Desktop section's boards.
const (
	// pickerWidth is the width of the Terminal picker's fill, and of a custom command's field.
	pickerWidth = 28
	// systemDefaultCopy names the terminal the user prefers.
	systemDefaultCopy = "System default"
	// customCopy is the menu entry that edits a command.
	customCopy = "Custom command…"
	// menuExtras are the menu's entries besides the terminals: System default and Custom command.
	menuExtras = 2
)

// loadTerminals reads the terminals the Terminal picker offers outside the update loop, the
// first time the Desktop section shows.
//
// Returns:
//   - tea.Cmd: the read, which delivers a TerminalsMsg, or nil when it ran already or the view
//     has nothing to read them with.
func (s *State) loadTerminals() tea.Cmd {
	finder := s.deps.Terminals
	if finder == nil || s.terminals.asked {
		return nil
	}

	s.terminals.asked = true

	return s.rt.Run(func(context.Context) tea.Msg {
		msg := TerminalsMsg{preferred: "", found: nil}

		preferred, err := finder.Default()
		if err == nil {
			msg.preferred = preferred.Name
		}

		for _, entry := range finder.Terminals() {
			msg.found = append(msg.found, terminalOption{id: entry.ID, name: entry.Name})
		}

		return msg
	})
}

// pickerText returns what the closed picker shows: System default and the terminal the user
// prefers, the chosen terminal's name, or the command.
//
// Returns:
//   - string: the text.
func (s *State) pickerText() string {
	choice := s.values.text(settings.TerminalKey)

	switch {
	case choice == "" && s.terminals.preferred != "":
		return systemDefaultCopy + style.Separator + s.terminals.preferred
	case choice == "":
		return systemDefaultCopy
	default:
		for _, option := range s.terminals.found {
			if option.id == choice {
				return option.name
			}
		}

		return choice
	}
}

// pickerValue returns the Terminal row's value: its field while a command is edited, or the
// picker, with its menu while open.
//
// Returns:
//   - paneValue: the value.
func (s *State) pickerValue() paneValue {
	if s.edit != nil && s.edit.key == settings.TerminalKey {
		return s.fieldValue(settings.TerminalKey)
	}

	value := noValue()

	value.text, value.kind = s.pickerText(), valuePicker
	value.menu, value.width = s.menuOf(settings.TerminalKey), pickerWidth

	return value
}

// terminalMenu returns the Terminal menu with the cursor on the entry desktop.terminal holds:
// System default, the installed terminals, and Custom command set apart by a rule.
//
// Returns:
//   - *pickerMenu: the menu.
func (s *State) terminalMenu() *pickerMenu {
	choice := s.values.text(settings.TerminalKey)
	rows := make([]pickerRow, 0, len(s.terminals.found)+menuExtras)

	rows = append(rows, pickerRow{name: systemDefaultCopy, value: "", custom: false})

	if s.terminals.preferred != "" {
		rows[0].name += style.Separator + s.terminals.preferred
	}

	for _, option := range s.terminals.found {
		rows = append(rows, pickerRow{name: option.name, value: option.id, custom: false})
	}

	rows = append(rows, pickerRow{name: customCopy, value: "", custom: true})

	chosen := len(rows) - 1
	if choice == "" {
		chosen = 0
	}

	for i, row := range rows[1 : len(rows)-1] {
		if row.value == choice {
			chosen = i + 1
		}
	}

	return &pickerMenu{
		rows: rows, key: settings.TerminalKey, width: pickerWidth, cursor: chosen, chosen: chosen, ruled: true,
	}
}

// editCommand edits the custom command in the Terminal row's field, from the one held, as Custom
// command in the menu does.
func (s *State) editCommand() {
	held := s.values.text(settings.TerminalKey)
	if held == "" || strings.HasSuffix(held, ".desktop") {
		held = ""
	}

	s.startEdit(settings.TerminalKey)
	s.edit.input.Wipe()
	s.edit.input.Insert(held)
}
