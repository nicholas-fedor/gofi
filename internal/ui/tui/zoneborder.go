// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package tui

import (
	tea "charm.land/bubbletea/v2"

	"github.com/nicholas-fedor/gofi/internal/ui/tui/canvas"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/layout"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/style"
	albumsview "github.com/nicholas-fedor/gofi/internal/ui/tui/view/albums"
)

// playlistToggleZone is a button of the list and grid toggle of the Playlists panel.
type playlistToggleZone struct {
	// grid reports whether the button shows the grid rather than the list.
	grid bool
}

// sourcePickerZone is the source picker in a panel's top border, which opens the source menu.
type sourcePickerZone struct{}

// sortPickerZone is the sort picker in a panel's top border, which opens the sort menu where the
// open view has one.
type sortPickerZone struct{}

// The panel borders' zones take clicks.
var (
	_ clicker = playlistToggleZone{grid: false}
	_ clicker = sourcePickerZone{}
	_ clicker = sortPickerZone{}
)

// click shows the list or the grid, as the view toggle key does when the other one shows.
//
// Parameters:
//   - model: the model.
//
// Returns:
//   - tea.Cmd: the command that loads the playlists the grid shows, or nil.
func (z playlistToggleZone) click(model *Model) tea.Cmd {
	if model.view.lists.grid.On() == z.grid {
		return nil
	}

	cmd, _ := model.gridKey(albumsview.ViewToggleKey)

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

// markPickers marks the source and sort pickers in the top border of the Albums or the Playlists
// panel, as pickerSpans finds them.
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
