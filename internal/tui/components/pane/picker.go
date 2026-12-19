// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package pane

import (
	"strings"

	"github.com/nicholas-fedor/gofi/internal/tui/components/form"
	"github.com/nicholas-fedor/gofi/internal/tui/components/menu"
	"github.com/nicholas-fedor/gofi/internal/tui/components/paging"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/canvas"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/layout"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/style"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/theme"
)

// PickerMenu is the open menu of a picker.
type PickerMenu struct {
	// Edit edits the setting in its field, as choosing an entry that is Custom does, or is nil.
	Edit func()
	// Key is the setting the menu chooses.
	Key string
	// Rows are its entries.
	Rows []PickerRow
	// Width is the width inside the menu's border, the picker's fill width for Terminal's.
	Width int
	// Cursor is the entry under the cursor.
	Cursor int
	// Chosen is the entry with the setting's value, or -1 for none.
	Chosen int
	// Ruled reports whether a rule sets the last entry apart, as Terminal's Custom command.
	Ruled bool
}

// PickerRow is an entry of a picker menu, with its name and the value choosing it writes.
type PickerRow struct {
	// Name is the entry's name.
	Name string
	// Value is the setting's value after the entry is chosen.
	Value string
	// Custom reports whether choosing it edits a command instead, as Terminal's Custom command.
	Custom bool
}

// PickerItemZone is the zone of an entry of the open picker menu.
type PickerItemZone struct {
	// Index is the entry's place in the menu.
	Index int
}

// PickerMenuZone is the open picker menu's box, between and around its entries.
type PickerMenuZone struct{}

// FieldEdit is a text setting being edited in its field.
type FieldEdit struct {
	// Key is the setting.
	Key string
	// Input is the field's text and cursor.
	Input form.Input
}

// Pickers and their menus, from the Playback and Desktop sections' boards.
const (
	// PickerPad is how many cells a picker's fill takes around its value, which are a space
	// before it and a space, the arrow and a space after it.
	PickerPad = 4
	// pickerArrowInset is how far the picker's arrow sits from the fill's right end.
	pickerArrowInset = 2
	// MenuInset is how far a menu entry's name starts from the menu's left border, after its
	// mark.
	MenuInset = 4
	// glyphChosen marks the entry with the setting's value.
	glyphChosen = "✓"
	// PickerWidth is the width of the Terminal picker's fill, and of a text setting's field.
	PickerWidth = 28
)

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
func drawPicker(cv *canvas.Canvas, end, row int, value *Value, stop int, pal *style.Palette) int {
	col := end - value.Width
	text, arrow := pal.Style(theme.Text, theme.SurfaceAlt, false), pal.Style(theme.TextMuted, theme.SurfaceAlt, false)

	if value.Menu != nil {
		text = pal.Style(theme.Accent, theme.SurfaceAlt, false)
		arrow = text
	}

	room := value.Width - PickerPad

	cv.Fill(col, row, value.Width, 1, text)
	cv.Text(col+1, row, canvas.Fit(value.Text, room), text, room)
	cv.Text(end-pickerArrowInset, row, strings.TrimSpace(style.MenuArrow), arrow, 1)
	cv.MarkHover(col, row, value.Width, 1, PickerZone{Stop: stop})

	return col
}

// drawPickerMenu draws an open picker menu over the pane, with its right border at the picker's
// end. The menu is above the picker's row, or below it when the pane has no room above. The
// entry with the setting's value takes a check, and a rule sets a ruled menu's last entry apart.
// Each entry takes clicks.
//
// Parameters:
//   - cv: the canvas to draw on.
//   - pane: the pane.
//   - line: the picker's row.
//   - open: the menu.
//   - pal: the styles to draw with.
func drawPickerMenu(cv *canvas.Canvas, pane, line *layout.Rect, open *PickerMenu, pal *style.Palette) {
	ruled := 0
	if open.Ruled {
		ruled = 1
	}

	end := line.Col + line.Width
	height := min(len(open.Rows)+ruled+style.BorderCells, pane.Height)
	box := layout.Rect{
		Col: end - open.Width - style.BorderCells, Row: line.Row - height, Width: open.Width + style.BorderCells,
		Height: height,
	}

	if box.Row < pane.Row {
		box.Row = min(line.Row+1, pane.Row+pane.Height-height)
	}

	surface := pal.Style(theme.Text, theme.Surface, false)
	style.DrawRoundBox(cv, &box, pal.Style(theme.BorderFocus, theme.Surface, false), surface)
	cv.Mark(box.Col, box.Row, box.Width, box.Height, PickerMenuZone{})

	shown := height - ruled - style.BorderCells
	first := paging.Scrolled(0, open.Cursor, shown, len(open.Rows))
	rule := len(open.Rows) - 1

	for i := first; i < min(first+shown, len(open.Rows)); i++ {
		row := box.Row + 1 + i - first
		if open.Ruled && i >= rule {
			row++
		}

		if open.Ruled && i == rule {
			cv.Text(box.Col+1, row-1, strings.Repeat(style.GlyphRule, box.Width-style.BorderCells),
				pal.Style(theme.Border, theme.Surface, false), -1)
		}

		entry := menu.Row{
			Mark: "", Name: open.Rows[i].Name, Label: "", MarkStyle: pal.Style(theme.Accent, theme.Surface, false),
			NameStyle: surface, LabelStyle: surface,
		}

		if i == open.Chosen {
			entry.Mark = glyphChosen
		}

		if i == open.Cursor {
			entry.Highlight(pal)
			cv.Fill(box.Col+1, row, box.Width-style.BorderCells, 1, pal.Cursor)
		}

		menu.DrawRow(cv, &box, row, &entry, MenuInset)
		cv.Mark(box.Col+1, row, box.Width-style.BorderCells, 1, PickerItemZone{Index: i})
	}
}

// drawField draws a text setting's field ending before a column: in focus with its caret and the
// focus line on the row below while it is edited, or its text on the input fill. The field is as
// wide as the picker it replaces. At that width the focus line ends the hint's row clear of the
// hint.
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
func drawField(cv *canvas.Canvas, end, row int, value *Value, pal *style.Palette) int {
	col := end - PickerWidth
	place := layout.Rect{Col: col, Row: row, Width: PickerWidth, Height: 1}

	input, focused := value.Input, value.Input != nil
	if !focused {
		shown := form.NewInput(value.Text)

		input = &shown
	}

	form.DrawField(cv, &place, &form.Field{
		Tag: nil, Input: input, Label: "", Width: 0, Focused: focused, Beside: false,
	}, pal)

	return col
}

// MenuAct returns the act of a picker, which enter opens.
//
// Parameters:
//   - key: the setting.
//   - open: what builds the picker's menu as it opens.
//
// Returns:
//   - *Act: the act.
func MenuAct(key string, open func() *PickerMenu) *Act {
	return &Act{Press: nil, Menu: open, Key: key, Choices: nil, Step: 0, Lo: 0, Hi: 0, Kind: ActMenu}
}
