// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package menu

import (
	"slices"
	"strings"

	"github.com/nicholas-fedor/gofi/internal/tui/components/paging"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/canvas"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/keymap"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/layout"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/style"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/theme"
)

// Which names a picker in the top border of a panel that lists a source.
type Which int

// ItemZone is the zone of an entry of a bar's open menu. A click on it chooses the entry.
type ItemZone struct {
	// Menu is the menu the entry is in.
	Menu Which
	// Index is the entry's position in the menu.
	Index int
}

// BoxZone is the zone of a bar's open menu between and around its entries.
type BoxZone struct{}

// PickerZone is the zone of a picker in a panel's top border. A click on it opens its menu.
type PickerZone struct {
	// Menu is the picker's menu.
	Menu Which
}

// Bar is the source picker and the sort picker in the top border of a panel that lists a source,
// with the menu one of them shows. It holds no lock, so only the update loop may use it.
type Bar struct {
	// open is the picker whose menu shows, or None.
	open Which
	// cursor is the position of the highlighted entry of the open menu.
	cursor int
}

// The pickers of a bar.
const (
	// None is no picker: the bar shows no menu.
	None Which = iota
	// SourcePicker is the source picker, whose menu lists the sources.
	SourcePicker
	// SortPicker is the sort picker, whose menu lists the orders.
	SortPicker
)

// Layout of a menu with status marks and counts, such as the source menu, from the source menu
// boards.
const (
	// MarkInset is how far the names of a menu with marks start from its left border: the
	// border, a space, the mark and a space. The names line up under the picker's text.
	MarkInset = 4
	// MarkChrome is how many cells of a row of a menu with marks hold neither the name nor its
	// label: the two borders, the spaces around the mark, the mark, and the space after the label.
	MarkChrome = 6
	// CountCells is the least room a count label takes, so the names of a menu line up however
	// many digits its counts have.
	CountCells = 5
)

// Copy of the pickers on a wide panel, from the 120x36 boards.
const (
	// sourcePrefix labels the source picker.
	sourcePrefix = "source "
	// sortPrefix labels the sort picker.
	sortPrefix = "sort "
	// arrowLead is how many cells the source menu's names start before the picker's arrow.
	arrowLead = 6
)

// Close closes the open menu.
func (b *Bar) Close() {
	b.open = None
}

// Cursor returns the position of the highlighted entry of the open menu.
//
// Returns:
//   - int: the position.
func (b *Bar) Cursor() int {
	return b.cursor
}

// Draw draws the open menu over the top of a panel, under its picker. The source menu's names
// start 6 cells before the source picker's arrow, after each entry's status mark, with a count
// label at least 5 cells wide. The sort menu's names line up under the sort picker's text. Each
// entry takes the clicks on it with its ItemZone, and the box takes the clicks between them with
// BoxZone. It draws nothing while no menu shows.
//
// Parameters:
//   - cv: the canvas to draw on.
//   - panel: the panel, including its border.
//   - menus: the pickers as the border shows them.
//   - rows: the open menu's entries.
//   - rule: the entry of the sort menu a rule shows above, or 0 for none.
//   - pal: the styles to draw with.
func (b *Bar) Draw(
	cv *canvas.Canvas, panel *layout.Rect, menus []style.Segment, rows []Row, rule int, pal *style.Palette,
) {
	open := b.open
	geometry := Layout{
		BoxTag: BoxZone{}, ItemTag: func(index int) any { return ItemZone{Menu: open, Index: index} },
		Rows: rows, Cursor: b.cursor, Inset: MarkInset, Chrome: MarkChrome, End: 0, LabelCells: CountCells,
		Rule: 0,
	}

	switch open {
	case SourcePicker:
		Draw(cv, panel, SourceCol(panel, menus), &geometry, pal)
	case SortPicker:
		geometry.Inset, geometry.Chrome, geometry.LabelCells, geometry.Rule = PlainInset, PlainChrome, 0, rule

		Draw(cv, panel, SortCol(panel, menus), &geometry, pal)
	default:
		// No menu shows.
	}
}

// Key acts on a key press while a menu shows. The list keys move the cursor over the menu's
// entries, enter closes the menu and chooses the entry under the cursor, and esc closes it, as
// the open menu's own key does: ctrl+s for the source menu and ctrl+o for the sort menu. Every
// other key does nothing, apart from the quit keys, which the bar leaves to the caller.
//
// Parameters:
//   - key: the key press.
//   - entries: how many entries the open menu lists.
//
// Returns:
//   - int: the entry chosen, or -1 when the key chose none.
//   - bool: whether the bar took the key.
func (b *Bar) Key(key string, entries int) (int, bool) {
	switch key {
	case keymap.Close, keymap.QuitGofi, keymap.QuitGofiShift, keymap.Quit:
		return -1, false
	case keymap.Up, keymap.ListUp, keymap.Down, keymap.ListDown:
		b.cursor = paging.Moved(b.cursor, entries, 0, key)
	case keymap.Enter:
		b.open = None

		if b.cursor < entries {
			return b.cursor, true
		}
	case keymap.Esc:
		b.open = None
	case keymap.SourceMenu, keymap.SortMenu:
		if (key == keymap.SourceMenu) == (b.open == SourcePicker) {
			b.open = None
		}
	default:
		// The open menu takes every other key and does nothing with it.
	}

	return -1, true
}

// Open shows a picker's menu with the cursor on an entry, and closes the other one.
//
// Parameters:
//   - menu: the picker.
//   - at: the entry the cursor starts on.
func (b *Bar) Open(menu Which, at int) {
	b.open, b.cursor = menu, max(at, 0)
}

// Point puts the cursor of the open menu on an entry, as a click on the entry does before it
// chooses it.
//
// Parameters:
//   - at: the entry.
func (b *Bar) Point(at int) {
	b.cursor = at
}

// Segments returns the pickers in a panel's top border: the source picker, then the sort picker
// after a separator. A picker whose menu shows takes the accent, and the rest takes text-muted. A
// wide panel labels each picker in text-dim, as the 120x36 boards show them.
//
// Parameters:
//   - source: the source picker's text, such as the name of the source listed.
//   - order: the sort picker's text, or "" for a panel with the source picker alone.
//   - width: the width of the panel, including its border.
//   - pal: the styles to draw with.
//
// Returns:
//   - []style.Segment: the pickers.
func (b *Bar) Segments(source, order string, width int, pal *style.Palette) []style.Segment {
	muted := pal.Style(theme.TextMuted, theme.Background, false)
	label := pal.Style(theme.TextDim, theme.Background, false)
	wide := layout.Wide(width)

	menus := []style.Segment{b.picker(SourcePicker, source, pal)}
	if wide {
		menus = slices.Insert(menus, 0, style.Segment{Style: label, Text: sourcePrefix})
	}

	if order == "" {
		return menus
	}

	menus = append(menus, style.Segment{Style: muted, Text: style.Separator})
	if wide {
		menus = append(menus, style.Segment{Style: label, Text: sortPrefix})
	}

	return append(menus, b.picker(SortPicker, order, pal))
}

// Showing returns the picker whose menu shows.
//
// Returns:
//   - Which: the picker, or None.
func (b *Bar) Showing() Which {
	return b.open
}

// picker returns a picker's segment: its text and the menu arrow, in the accent while its menu
// shows.
//
// Parameters:
//   - menu: the picker.
//   - text: the picker's text.
//   - pal: the styles to draw with.
//
// Returns:
//   - style.Segment: the segment.
func (b *Bar) picker(menu Which, text string, pal *style.Palette) style.Segment {
	paint := pal.Style(theme.TextMuted, theme.Background, false)
	if b.open == menu {
		paint = pal.Style(theme.Accent, theme.Background, false)
	}

	return style.Segment{Style: paint, Text: text + style.MenuArrow}
}

// MarkPickers marks both pickers in a panel's top border, each with its PickerZone.
//
// Parameters:
//   - cv: the canvas to mark.
//   - area: the panel, including its border.
//   - menus: the pickers as the border shows them.
func MarkPickers(cv *canvas.Canvas, area *layout.Rect, menus []style.Segment) {
	source, order := Spans(area, menus)

	cv.Mark(source.Col, source.Row, source.Width, source.Height, PickerZone{Menu: SourcePicker})
	cv.Mark(order.Col, order.Row, order.Width, order.Height, PickerZone{Menu: SortPicker})
}

// MarkSourcePicker marks the source picker alone in a panel's top border, with its PickerZone.
//
// Parameters:
//   - cv: the canvas to mark.
//   - area: the panel, including its border.
//   - menus: the pickers as the border shows them.
func MarkSourcePicker(cv *canvas.Canvas, area *layout.Rect, menus []style.Segment) {
	source, _ := Spans(area, menus)

	cv.Mark(source.Col, source.Row, source.Width, source.Height, PickerZone{Menu: SourcePicker})
}

// SortCol returns the column of the sort picker's text in a panel's top border, where the sort
// menu's names start.
//
// Parameters:
//   - area: the panel, including its border.
//   - menus: the pickers as the border shows them.
//
// Returns:
//   - int: the column.
func SortCol(area *layout.Rect, menus []style.Segment) int {
	col := style.MenusCol(area, menus)
	for _, seg := range menus[:max(len(menus)-1, 0)] {
		col += canvas.Width(seg.Text)
	}

	return col
}

// SourceCol returns the column the source menu's names start at: 6 cells before the source
// picker's arrow, so a short name still lines up with the menu's marks.
//
// Parameters:
//   - area: the panel, including its border.
//   - menus: the pickers as the border shows them.
//
// Returns:
//   - int: the column.
func SourceCol(area *layout.Rect, menus []style.Segment) int {
	col := style.MenusCol(area, menus)

	for _, seg := range menus {
		width := canvas.Width(seg.Text)
		if strings.HasSuffix(seg.Text, style.MenuArrow) {
			return col + width - 1 - arrowLead
		}

		col += width
	}

	return col
}

// Spans returns where the pickers sit in a panel's top border. The source picker runs from the
// start of the menus to the separator, and the sort picker from after the separator to the end.
// Menus without a separator are the source picker whole.
//
// Parameters:
//   - area: the panel, including its border.
//   - menus: the pickers as the border shows them.
//
// Returns:
//   - source: the source picker's span.
//   - order: the sort picker's span, or the zero layout.Rect for none.
//
//nolint:nonamedreturns // Same-type returns need names.
func Spans(area *layout.Rect, menus []style.Segment) (source, order layout.Rect) {
	start := style.MenusCol(area, menus)
	col := start

	for _, seg := range menus {
		if seg.Text == style.Separator {
			after := col + canvas.Width(seg.Text)
			end := start + style.MenusWidth(menus)

			return layout.Rect{Col: start, Row: area.Row, Width: col - start, Height: 1},
				layout.Rect{Col: after, Row: area.Row, Width: end - after, Height: 1}
		}

		col += canvas.Width(seg.Text)
	}

	return layout.Rect{Col: start, Row: area.Row, Width: col - start, Height: 1}, layout.Rect{}
}

// SortRows returns the entries of a sort menu as Draw draws them, in text on the menu's surface.
//
// Parameters:
//   - names: the orders, in the menu's order.
//   - pal: the styles to draw with.
//
// Returns:
//   - []Row: the rows.
func SortRows(names []string, pal *style.Palette) []Row {
	plain := pal.Style(theme.Text, theme.Surface, false)
	rows := make([]Row, 0, len(names))

	for _, name := range names {
		rows = append(rows, Row{
			Mark: "", Name: name, Label: "", MarkStyle: plain, NameStyle: plain, LabelStyle: plain,
		})
	}

	return rows
}
