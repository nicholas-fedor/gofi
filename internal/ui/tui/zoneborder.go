// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package tui

import (
	tea "charm.land/bubbletea/v2"

	"github.com/nicholas-fedor/gofi/internal/ui/tui/canvas"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/layout"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/style"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/widget/menu"
)

// sourcePickerZone is the source picker in a panel's top border, which opens the source menu.
type sourcePickerZone struct{}

// The panel borders' zones take clicks.
var _ clicker = sourcePickerZone{}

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

// markSourcePicker marks the source picker in a panel's top border, for the panels whose sort
// opens no menu. It runs from the start of the menus to the separator, or takes the menus whole
// without one.
//
// Parameters:
//   - cv: the canvas to mark.
//   - area: the panel area.
//   - spec: what the borders show.
func markSourcePicker(cv *canvas.Canvas, area *layout.Rect, spec *style.Panel) {
	source, _ := menu.Spans(area, spec.Menus)

	cv.Mark(source.Col, source.Row, source.Width, source.Height, sourcePickerZone{})
}
