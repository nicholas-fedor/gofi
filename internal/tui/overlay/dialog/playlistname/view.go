// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package playlistname

import (
	"github.com/nicholas-fedor/gofi/internal/tui/components/box"
	"github.com/nicholas-fedor/gofi/internal/tui/components/form"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/canvas"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/layout"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/style"
	"github.com/nicholas-fedor/gofi/internal/tui/overlay/dialog"
)

// Draw draws the dialog in the middle of area: the Name field, the status line, and Cancel and
// the save at the right.
//
// Parameters:
//   - cv: the canvas to draw on.
//   - area: what the dialog shows over.
//   - pal: the styles to draw with.
func (d *Dialog) Draw(cv *canvas.Canvas, area *layout.Rect, pal *style.Palette) {
	rect := box.DrawBox(cv, area, d.title, box.FormWidth, form.Height(1), pal)
	at := d.focus.At

	form.Draw(cv, &rect, []form.Field{{
		Tag: dialog.ControlZone{Index: FieldControl}, Input: &d.name, Label: form.NameCopy,
		Focused: at == FieldControl, Width: 0, Beside: false,
	}}, &d.status, nil, []form.Button{
		{
			Tag: dialog.ControlZone{Index: CancelControl}, Label: box.CancelCopy, Kind: form.ButtonPlain,
			Focused: at == CancelControl,
		},
		{
			Tag: dialog.ControlZone{Index: SaveControl}, Label: d.action, Kind: form.ButtonPrimary,
			Focused: at == SaveControl,
		},
	}, pal)
}

// Gaps returns the dialog's blank rows in the order a short area leaves them out.
//
// Returns:
//   - []int: the rows, as [form.Gaps] gives them.
func (d *Dialog) Gaps() []int {
	return form.Gaps(1)
}
