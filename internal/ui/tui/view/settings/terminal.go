// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package settings

import (
	"context"
	"strings"

	tea "charm.land/bubbletea/v2"

	"github.com/nicholas-fedor/gofi/internal/desktop/terminal"
	"github.com/nicholas-fedor/gofi/internal/ui/theme"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/canvas"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/keymap"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/layout"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/paging"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/style"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/widget/menu"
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

// TerminalItemZone is the zone of an entry of the open Terminal menu.
type TerminalItemZone struct {
	// Index is the entry's place in the menu.
	Index int
}

// PickerZone is the Terminal picker in the Desktop section's pane.
type PickerZone struct {
	// Stop is the picker's line among the lines the cursor stops on.
	Stop int
}

// PickerMenuZone is the open Terminal menu's box, between and around its entries.
type PickerMenuZone struct{}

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

// pickerMenu is the open Terminal menu.
type pickerMenu struct {
	// rows are its entries, System default first and Custom command last.
	rows []pickerRow
	// cursor is the entry under the cursor.
	cursor int
	// chosen is the entry desktop.terminal holds, or -1 for a custom command.
	chosen int
}

// pickerRow is an entry of the Terminal menu: its name and the value choosing it writes.
type pickerRow struct {
	// name is the entry's name.
	name string
	// value is what desktop.terminal holds after it is chosen.
	value string
	// custom reports whether choosing it edits a command instead.
	custom bool
}

// The Terminal picker and its menu, from the Desktop section's boards.
const (
	// pickerWidth is the width of the picker's fill, and of a custom command's field.
	pickerWidth = 28
	// pickerArrowInset is how far the picker's arrow sits from the fill's right end.
	pickerArrowInset = 2
	// menuInset is how far a menu entry's name starts from the menu's left border, after its
	// mark.
	menuInset = 4
	// systemDefaultCopy names the terminal the user prefers.
	systemDefaultCopy = "System default"
	// customCopy is the menu entry that edits a command.
	customCopy = "Custom command…"
	// glyphChosen marks the entry desktop.terminal holds.
	glyphChosen = "✓"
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

	return s.deps.Run(func(context.Context) tea.Msg {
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
	choice := s.values.text(terminalKey)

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
	if s.edit != nil && s.edit.key == terminalKey {
		return s.fieldValue(terminalKey)
	}

	value := noValue()

	value.text, value.kind, value.menu = s.pickerText(), valuePicker, s.menu

	return value
}

// openMenu opens the Terminal menu with the cursor on the entry desktop.terminal holds.
func (s *State) openMenu() {
	choice := s.values.text(terminalKey)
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

	s.menu = &pickerMenu{rows: rows, cursor: chosen, chosen: chosen}
}

// menuKey handles a key press while the Terminal menu is open: the list keys move the cursor,
// enter chooses, and esc closes it. The close and quit keys are left to the caller.
//
// Parameters:
//   - key: the key press.
//
// Returns:
//   - tea.Cmd: the write of a terminal chosen, or nil.
//   - bool: whether the menu took the key, which it does for every key but those.
func (s *State) menuKey(key string) (tea.Cmd, bool) {
	switch key {
	case keymap.Quit, keymap.Close, keymap.QuitGofi, keymap.QuitGofiShift:
		return nil, false
	case keymap.Esc:
		s.menu = nil

		return nil, true
	case keymap.Enter:
		return s.pickTerminal(s.menu.cursor), true
	default:
		s.menu.cursor = paging.Moved(s.menu.cursor, len(s.menu.rows), 0, key)

		return nil, true
	}
}

// clickMenu handles a click on the Terminal picker or its open menu: the picker takes the cursor
// and opens the menu, or closes it when open, an entry is chosen, and the box between the
// entries keeps the menu open.
//
// Parameters:
//   - tag: the tag of the zone the click hit.
//
// Returns:
//   - tea.Cmd: the write of a terminal chosen, or nil.
//   - bool: whether the click was the picker's or its menu's.
func (s *State) clickMenu(tag any) (tea.Cmd, bool) {
	switch zone := tag.(type) {
	case TerminalItemZone:
		if s.menu == nil {
			return nil, false
		}

		return s.pickTerminal(zone.Index), true
	case PickerMenuZone:
		return nil, s.menu != nil
	case PickerZone:
		s.clickPicker(zone)

		return nil, true
	default:
		return nil, false
	}
}

// clickPicker moves the cursor to the Terminal picker's line and opens its menu, or closes the
// menu when it is open.
//
// Parameters:
//   - zone: the picker.
func (s *State) clickPicker(zone PickerZone) {
	open := s.menu != nil

	s.menu = nil

	act, ok := s.pointLine(zone.Stop)
	if ok && act != nil && act.kind == actMenu && !open {
		s.openMenu()
	}
}

// pickTerminal takes an entry of the Terminal menu: a terminal is written, and Custom command edits
// the command in the row's field, from the one held.
//
// Parameters:
//   - index: the entry.
//
// Returns:
//   - tea.Cmd: the write, or nil for Custom command.
func (s *State) pickTerminal(index int) tea.Cmd {
	row := s.menu.rows[min(max(index, 0), len(s.menu.rows)-1)]

	s.menu = nil

	if !row.custom {
		return s.Write(terminalKey, row.value)
	}

	held := s.values.text(terminalKey)
	if held == "" || strings.HasSuffix(held, ".desktop") {
		held = ""
	}

	s.startEdit(terminalKey)
	s.edit.input.Wipe()
	s.edit.input.Insert(held)

	return nil
}

// drawPicker draws the Terminal picker ending before a column: its text and arrow on the input
// fill, in the accent while its menu is open. It takes clicks, which open the menu.
//
// Parameters:
//   - cv: the canvas to draw on.
//   - end: the column after the picker.
//   - row: the row.
//   - value: the picker's value.
//   - stop: the picker's line among the lines the cursor stops on.
//   - pal: the styles to draw with.
//
// Returns:
//   - int: the picker's first column.
func drawPicker(cv *canvas.Canvas, end, row int, value *paneValue, stop int, pal *style.Palette) int {
	col := end - pickerWidth
	text, arrow := pal.Style(theme.Text, theme.SurfaceAlt, false), pal.Style(theme.TextMuted, theme.SurfaceAlt, false)

	if value.menu != nil {
		text = pal.Style(theme.Accent, theme.SurfaceAlt, false)
		arrow = text
	}

	room := pickerWidth - 1 - pickerArrowInset - 1

	cv.Fill(col, row, pickerWidth, 1, text)
	cv.Text(col+1, row, canvas.Fit(value.text, room), text, room)
	cv.Text(end-pickerArrowInset, row, strings.TrimSpace(style.MenuArrow), arrow, 1)
	cv.Mark(col, row, pickerWidth, 1, PickerZone{Stop: stop})

	return col
}

// drawPickerMenu draws the open Terminal menu over the pane, its right border at the picker's
// end, above the picker's row, or below it when the pane has no room above. The entry the
// setting holds takes a check, a rule sets Custom command apart, and each entry takes clicks.
//
// Parameters:
//   - cv: the canvas to draw on.
//   - pane: the pane.
//   - line: the picker's row.
//   - open: the menu.
//   - pal: the styles to draw with.
func drawPickerMenu(cv *canvas.Canvas, pane, line *layout.Rect, open *pickerMenu, pal *style.Palette) {
	const ruled = 1

	end := line.Col + line.Width
	height := min(len(open.rows)+ruled+style.BorderCells, pane.Height)
	box := layout.Rect{
		Col: end - pickerWidth - style.BorderCells, Row: line.Row - height, Width: pickerWidth + style.BorderCells,
		Height: height,
	}

	if box.Row < pane.Row {
		box.Row = min(line.Row+1, pane.Row+pane.Height-height)
	}

	surface := pal.Style(theme.Text, theme.Surface, false)
	style.DrawRoundBox(cv, &box, pal.Style(theme.BorderFocus, theme.Surface, false), surface)
	cv.Mark(box.Col, box.Row, box.Width, box.Height, PickerMenuZone{})

	shown := height - ruled - style.BorderCells
	first := paging.Scrolled(0, open.cursor, shown, len(open.rows))
	rule := len(open.rows) - 1

	for i := first; i < min(first+shown, len(open.rows)); i++ {
		row := box.Row + 1 + i - first
		if i >= rule {
			row++
		}

		if i == rule {
			cv.Text(box.Col+1, row-1, strings.Repeat(style.GlyphRule, box.Width-style.BorderCells),
				pal.Style(theme.Border, theme.Surface, false), -1)
		}

		entry := menu.Row{
			Mark: "", Name: open.rows[i].name, Label: "", MarkStyle: pal.Style(theme.Accent, theme.Surface, false),
			NameStyle: surface, LabelStyle: surface,
		}

		if i == open.chosen {
			entry.Mark = glyphChosen
		}

		if i == open.cursor {
			entry.Highlight(pal)
			cv.Fill(box.Col+1, row, box.Width-style.BorderCells, 1, pal.Cursor)
		}

		menu.DrawRow(cv, &box, row, &entry, menuInset)
		cv.Mark(box.Col+1, row, box.Width-style.BorderCells, 1, TerminalItemZone{Index: i})
	}
}
