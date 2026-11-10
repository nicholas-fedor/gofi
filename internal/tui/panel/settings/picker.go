// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package settings

import (
	"strconv"
	"strings"

	tea "charm.land/bubbletea/v2"

	"github.com/nicholas-fedor/gofi/internal/format"
	"github.com/nicholas-fedor/gofi/internal/settings"
	"github.com/nicholas-fedor/gofi/internal/tui/components/menu"
	"github.com/nicholas-fedor/gofi/internal/tui/components/paging"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/canvas"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/keymap"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/layout"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/style"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/theme"
)

// PickerItemZone is the zone of an entry of the open picker menu.
type PickerItemZone struct {
	// Index is the entry's place in the menu.
	Index int
}

// PickerZone is a picker in a section's pane, such as Sample rate's or Terminal's.
type PickerZone struct {
	// Stop is the picker's line among the lines the cursor stops on.
	Stop int
}

// PickerMenuZone is the open picker menu's box, between and around its entries.
type PickerMenuZone struct{}

// pickerMenu is the open menu of a picker.
type pickerMenu struct {
	// key is the setting the menu chooses.
	key string
	// rows are its entries.
	rows []pickerRow
	// width is the width inside the menu's border, the picker's fill width for Terminal's.
	width int
	// cursor is the entry under the cursor.
	cursor int
	// chosen is the entry the setting holds, or -1 for none.
	chosen int
	// ruled reports whether a rule sets the last entry apart, as Terminal's Custom command.
	ruled bool
}

// pickerRow is an entry of a picker menu: its name and the value choosing it writes.
type pickerRow struct {
	// name is the entry's name.
	name string
	// value is what the setting holds after it is chosen.
	value string
	// custom reports whether choosing it edits a command instead, as Terminal's Custom command.
	custom bool
}

// Pickers and their menus, from the Playback and Desktop sections' boards.
const (
	// pickerPad is how many cells a picker's fill takes around its value: a space before it, and
	// a space, the arrow and a space after it.
	pickerPad = 4
	// pickerArrowInset is how far the picker's arrow sits from the fill's right end.
	pickerArrowInset = 2
	// menuInset is how far a menu entry's name starts from the menu's left border, after its
	// mark.
	menuInset = 4
	// glyphChosen marks the entry the setting holds.
	glyphChosen = "✓"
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
	case PickerItemZone:
		if s.menu == nil {
			return nil, false
		}

		return s.pickEntry(zone.Index), true
	case PickerMenuZone:
		return nil, s.menu != nil
	case PickerZone:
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
func (s *State) clickPicker(zone PickerZone) {
	open := s.menu != nil

	s.menu = nil

	act, ok := s.pointLine(zone.Stop)
	if ok && act != nil && act.kind == actMenu && !open {
		s.openMenu(act.key)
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
		return s.pickEntry(s.menu.cursor), true
	default:
		s.menu.cursor = paging.Moved(s.menu.cursor, len(s.menu.rows), 0, key)

		return nil, true
	}
}

// menuOf returns the open menu when it is the one of a setting's picker.
//
// Parameters:
//   - key: the setting.
//
// Returns:
//   - *pickerMenu: the menu, or nil when no menu or another picker's is open.
func (s *State) menuOf(key string) *pickerMenu {
	if s.menu == nil || s.menu.key != key {
		return nil
	}

	return s.menu
}

// openMenu opens the menu of a setting's picker, with the cursor on the entry the setting holds.
//
// Parameters:
//   - key: the setting, which names the picker.
func (s *State) openMenu(key string) {
	switch key {
	case settings.TerminalKey:
		s.menu = s.terminalMenu()
	case settings.SampleRateKey:
		s.menu = s.rateMenu()
	default:
		s.menu = nil
	}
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
	row, key := s.menu.rows[min(max(index, 0), len(s.menu.rows)-1)], s.menu.key

	s.menu = nil

	if row.custom {
		s.editCommand()

		return nil
	}

	return s.write(key, row.value)
}

// rateMenu returns the Sample rate menu: Auto and then each rate the setting offers. The cursor
// is on the one the setting holds.
//
// Returns:
//   - *pickerMenu: the menu.
func (s *State) rateMenu() *pickerMenu {
	choices := s.values[settings.SampleRateKey].Def.Choices
	rows := make([]pickerRow, 0, len(choices))
	held, chosen, longest := s.values.Text(settings.SampleRateKey), 0, 0

	for i, choice := range choices {
		name := rateLabel(choice)

		rows = append(rows, pickerRow{name: name, value: choice, custom: false})
		longest = max(longest, len([]rune(name)))

		if choice == held {
			chosen = i
		}
	}

	// The names start after the mark, and a space follows the longest.
	width := menuInset - 1 + longest + 1

	return &pickerMenu{
		rows: rows, key: settings.SampleRateKey, width: width, cursor: chosen, chosen: chosen, ruled: false,
	}
}

// ratePickerValue returns the Sample rate row's picker, as wide as the rate it shows. The picker
// carries its menu while open.
//
// Returns:
//   - paneValue: the value.
func (s *State) ratePickerValue() paneValue {
	value := noValue()
	text := rateLabel(s.values.Text(settings.SampleRateKey))

	value.text, value.kind, value.menu = text, valuePicker, s.menuOf(settings.SampleRateKey)
	value.width = len([]rune(text)) + pickerPad

	return value
}

// drawPicker draws a picker ending before a column: its text and arrow on the input fill, in the
// accent while its menu is open. It takes clicks, which open the menu.
//
// Parameters:
//   - cv: the canvas to draw on.
//   - end: the column after the picker.
//   - row: the row.
//   - value: the picker's value, whose width is its fill's.
//   - stop: the picker's line among the lines the cursor stops on.
//   - pal: the styles to draw with.
//
// Returns:
//   - int: the picker's first column.
func drawPicker(cv *canvas.Canvas, end, row int, value *paneValue, stop int, pal *style.Palette) int {
	col := end - value.width
	text, arrow := pal.Style(theme.Text, theme.SurfaceAlt, false), pal.Style(theme.TextMuted, theme.SurfaceAlt, false)

	if value.menu != nil {
		text = pal.Style(theme.Accent, theme.SurfaceAlt, false)
		arrow = text
	}

	room := value.width - pickerPad

	cv.Fill(col, row, value.width, 1, text)
	cv.Text(col+1, row, canvas.Fit(value.text, room), text, room)
	cv.Text(end-pickerArrowInset, row, strings.TrimSpace(style.MenuArrow), arrow, 1)
	cv.Mark(col, row, value.width, 1, PickerZone{Stop: stop})

	return col
}

// drawPickerMenu draws an open picker menu over the pane, with its right border at the picker's
// end. The menu sits above the picker's row, or below it when the pane has no room above. The
// entry the setting holds takes a check, and a rule sets a ruled menu's last entry apart. Each
// entry takes clicks.
//
// Parameters:
//   - cv: the canvas to draw on.
//   - pane: the pane.
//   - line: the picker's row.
//   - open: the menu.
//   - pal: the styles to draw with.
func drawPickerMenu(cv *canvas.Canvas, pane, line *layout.Rect, open *pickerMenu, pal *style.Palette) {
	ruled := 0
	if open.ruled {
		ruled = 1
	}

	end := line.Col + line.Width
	height := min(len(open.rows)+ruled+style.BorderCells, pane.Height)
	box := layout.Rect{
		Col: end - open.width - style.BorderCells, Row: line.Row - height, Width: open.width + style.BorderCells,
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
		if open.ruled && i >= rule {
			row++
		}

		if open.ruled && i == rule {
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
		cv.Mark(box.Col+1, row, box.Width-style.BorderCells, 1, PickerItemZone{Index: i})
	}
}

// rateLabel returns how the Sample rate picker and its menu name a rate.
//
// Parameters:
//   - choice: the setting's text, auto or a rate in Hz.
//
// Returns:
//   - string: Auto, or the rate, such as 44.1 kHz.
func rateLabel(choice string) string {
	hz, err := strconv.Atoi(choice)
	if err != nil {
		return autoRateCopy
	}

	return format.Rate(hz)
}
