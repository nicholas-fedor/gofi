// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package desktop

import (
	"context"
	"strings"

	tea "charm.land/bubbletea/v2"

	"github.com/nicholas-fedor/gofi/internal/desktop/terminal"
	"github.com/nicholas-fedor/gofi/internal/settings"
	"github.com/nicholas-fedor/gofi/internal/tui/components/pane"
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
	choice := s.host.Values().Text(settings.TerminalKey)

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

// pickerValue returns the Terminal row's value.
//
// It is the row's field while a command is edited, or the picker, with its menu while open.
//
// Returns:
//   - pane.Value: the value.
func (s *State) pickerValue() pane.Value {
	if s.host.Editing(settings.TerminalKey) {
		return s.host.FieldValue(settings.TerminalKey)
	}

	value := pane.NoValue()

	value.Text, value.Kind = s.pickerText(), pane.ValuePicker
	value.Menu, value.Width = s.host.MenuOf(settings.TerminalKey), pane.PickerWidth

	return value
}

// terminalMenu returns the Terminal menu with the cursor on the entry desktop.terminal holds:
// System default, the installed terminals, and Custom command set apart by a rule.
//
// Returns:
//   - *pane.PickerMenu: the menu.
func (s *State) terminalMenu() *pane.PickerMenu {
	choice := s.host.Values().Text(settings.TerminalKey)
	rows := make([]pane.PickerRow, 0, len(s.terminals.found)+menuExtras)

	rows = append(rows, pane.PickerRow{Name: systemDefaultCopy, Value: "", Custom: false})

	if s.terminals.preferred != "" {
		rows[0].Name += style.Separator + s.terminals.preferred
	}

	for _, option := range s.terminals.found {
		rows = append(rows, pane.PickerRow{Name: option.name, Value: option.id, Custom: false})
	}

	rows = append(rows, pane.PickerRow{Name: customCopy, Value: "", Custom: true})

	chosen := len(rows) - 1
	if choice == "" {
		chosen = 0
	}

	for i, row := range rows[1 : len(rows)-1] {
		if row.Value == choice {
			chosen = i + 1
		}
	}

	return &pane.PickerMenu{
		Edit: s.editCommand, Rows: rows, Key: settings.TerminalKey, Width: pane.PickerWidth, Cursor: chosen,
		Chosen: chosen, Ruled: true,
	}
}

// editCommand edits the custom command in the Terminal row's field, from the one held, as Custom
// command in the menu does.
func (s *State) editCommand() {
	held := s.host.Values().Text(settings.TerminalKey)
	if held == "" || strings.HasSuffix(held, ".desktop") {
		held = ""
	}

	s.host.EditWith(settings.TerminalKey, held)
}
