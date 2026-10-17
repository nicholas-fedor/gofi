// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package tui

import (
	"slices"

	tea "charm.land/bubbletea/v2"

	"github.com/nicholas-fedor/gofi/internal/sources"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/canvas"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/layout"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/style"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/widget/table"
)

// viewToggleZone is a button of the list and grid toggle of the Albums or Playlists panel.
type viewToggleZone struct {
	// grid reports whether the button shows the grid rather than the list.
	grid bool
}

// sourcePickerZone is the source picker in a panel's top border, which opens the source menu.
type sourcePickerZone struct{}

// sortPickerZone is the sort picker in the Albums panel's top border, which opens the sort menu.
type sortPickerZone struct{}

// columnZone is the title of an Albums table column that names an order, which lists the albums
// in it.
type columnZone struct {
	// order is the order the column lists in.
	order sources.AlbumSort
}

// The panel borders' zones take clicks.
var (
	_ clicker = viewToggleZone{grid: false}
	_ clicker = sourcePickerZone{}
	_ clicker = sortPickerZone{}
	_ clicker = columnZone{order: 0}
)

// click shows the list or the grid, as the view toggle key does when the other one shows.
//
// Parameters:
//   - model: the model.
//
// Returns:
//   - tea.Cmd: the command that loads the albums the grid shows, or nil.
func (z viewToggleZone) click(model *Model) tea.Cmd {
	if model.view.openShelf().grid.on == z.grid {
		return nil
	}

	cmd, _ := model.gridKey(viewToggleKey)

	return cmd
}

// click opens the source menu over the panel's picker, as ctrl+s does. While the menu is open,
// a click on the picker is outside it, which closes it.
//
// Parameters:
//   - model: the model.
//
// Returns:
//   - tea.Cmd: nil.
func (sourcePickerZone) click(model *Model) tea.Cmd {
	model.openMenu()

	return nil
}

// click opens the sort menu over the panel's picker, as ctrl+o does, where the open view has a
// sort menu. The Playlists view lists in one order and has none.
//
// Parameters:
//   - model: the model.
//
// Returns:
//   - tea.Cmd: nil.
func (sortPickerZone) click(model *Model) tea.Cmd {
	if model.sortAllowed() {
		model.openSort()
	}

	return nil
}

// click lists the albums in the column's order, as choosing it in the sort menu does.
//
// Parameters:
//   - model: the model.
//
// Returns:
//   - tea.Cmd: the commands for the first pages in the order, or nil when it is in use already.
func (z columnZone) click(model *Model) tea.Cmd {
	return model.sortBy(z.order)
}

// markToolbar marks the segments of a panel's toolbar, each with the tag tags gives it. A segment
// past the end of tags, or with a nil tag, gets no zone.
//
// Parameters:
//   - cv: the canvas to mark.
//   - area: the panel area.
//   - spec: what the borders show.
//   - tags: the tag of each segment.
func markToolbar(cv *canvas.Canvas, area *layout.Rect, spec *style.Panel, tags []any) {
	col := style.ToolbarCol(area, spec)

	for i, seg := range spec.Toolbar {
		width := canvas.Width(seg.Text)

		if i < len(tags) && tags[i] != nil {
			cv.Mark(col, area.Row, width, 1, tags[i])
		}

		col += width
	}
}

// markPickers marks the source and sort pickers in the Albums panel's top border, as
// pickerSpans finds them.
//
// Parameters:
//   - cv: the canvas to mark.
//   - area: the panel area.
//   - spec: what the borders show.
func markPickers(cv *canvas.Canvas, area *layout.Rect, spec *style.Panel) {
	source, order := pickerSpans(area, spec)

	cv.Mark(source.Col, source.Row, source.Width, source.Height, sourcePickerZone{})
	cv.Mark(order.Col, order.Row, order.Width, order.Height, sortPickerZone{})
}

// markSourcePicker marks the source picker in a panel's top border, as pickerSpans finds it, for
// the panels whose sort opens no menu.
//
// Parameters:
//   - cv: the canvas to mark.
//   - area: the panel area.
//   - spec: what the borders show.
func markSourcePicker(cv *canvas.Canvas, area *layout.Rect, spec *style.Panel) {
	source, _ := pickerSpans(area, spec)

	cv.Mark(source.Col, source.Row, source.Width, source.Height, sourcePickerZone{})
}

// pickerSpans returns where the pickers in a panel's top border are: the source picker from the
// start of the menus to the separator, with its name in a wide panel, and the sort picker after
// the separator, with its name too. Menus without a separator are the source picker alone.
//
// Parameters:
//   - area: the panel area.
//   - spec: what the borders show.
//
// Returns:
//   - source: the source picker's cells.
//   - order: the sort picker's cells, or the zero rect when the menus have no separator.
//
//nolint:nonamedreturns // Same-type returns need names.
func pickerSpans(area *layout.Rect, spec *style.Panel) (source, order layout.Rect) {
	start := style.MenusCol(area, spec.Menus)
	col := start

	for _, seg := range spec.Menus {
		if seg.Text == style.Separator {
			after := col + canvas.Width(seg.Text)
			end := start + style.MenusWidth(spec.Menus)

			return layout.Rect{Col: start, Row: area.Row, Width: col - start, Height: 1},
				layout.Rect{Col: after, Row: area.Row, Width: end - after, Height: 1}
		}

		col += canvas.Width(seg.Text)
	}

	return layout.Rect{Col: start, Row: area.Row, Width: col - start, Height: 1}, layout.Rect{}
}

// markColumns marks the titles of the Albums table's columns that name an order the active source
// offers: the album name, the artist, the year and the time added.
//
// Parameters:
//   - cv: the canvas to mark.
//   - row: the header row.
//   - columns: the table's columns, in the order of a row's cells.
//   - offered: the orders the active source lists in.
func markColumns(cv *canvas.Canvas, row int, columns []table.Column, offered []sources.AlbumSort) {
	for i, col := range columns {
		order, ok := columnOrder(i)
		if !ok || !slices.Contains(offered, order) {
			continue
		}

		cv.Mark(col.Col, row, col.Width, 1, columnZone{order: order})
	}
}

// columnOrder returns the order an Albums table column lists in.
//
// Parameters:
//   - cell: the column's place in a row's cells.
//
// Returns:
//   - sources.AlbumSort: the order.
//   - bool: false for a column that names no order, such as the length.
func columnOrder(cell int) (sources.AlbumSort, bool) {
	switch cell {
	case cellTitle:
		return sources.SortName, true
	case cellArtist:
		return sources.SortArtist, true
	case cellYear:
		return sources.SortYear, true
	case cellAdded:
		return sources.SortAdded, true
	default:
		return sources.SortAdded, false
	}
}
