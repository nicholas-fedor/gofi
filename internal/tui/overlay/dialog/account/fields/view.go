// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package fields

import (
	"slices"

	"github.com/nicholas-fedor/gofi/internal/httpx"
	"github.com/nicholas-fedor/gofi/internal/tui/components/form"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/canvas"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/layout"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/style"
	"github.com/nicholas-fedor/gofi/internal/tui/overlay/dialog"
	"github.com/nicholas-fedor/gofi/internal/tui/overlay/dialog/account/kind"
)

// Draw draws a method whose fields sign in at once: the form of its fields, after an edit's Name,
// with the buttons at the left and at the right.
//
// A method with fewer fields than the dialog's box has room for leaves the rest blank.
//
// Parameters:
//   - cv: the canvas to draw on.
//   - rect: the dialog's box.
//   - look: how the dialog shows.
//   - pal: the styles to draw with.
func (s *Set) Draw(cv *canvas.Canvas, rect *layout.Rect, look *kind.Look, pal *style.Palette) {
	shown := make([]form.Field, 0, look.Rows)
	if look.Name != nil {
		shown = append(shown, form.Field{
			Tag: dialog.ControlZone{Index: 0}, Input: look.Name, Label: form.NameCopy, Focused: look.Focus == 0,
		})
	}

	for i, field := range look.Fields {
		control := look.Offset + i

		shown = append(shown, form.Field{
			Tag: dialog.ControlZone{Index: control}, Input: s.Input(field.Name), Label: field.Label,
			Focused: look.Focus == control,
		})
	}

	for len(shown) < look.Rows {
		shown = append(shown, form.Field{Tag: nil, Input: nil, Label: "", Focused: false})
	}

	form.Draw(cv, rect, shown, &look.Status, look.Left, look.Right, pal)
}

// DrawNotes draws what reads under the fields away from the focus: unchanged under the empty
// fields that keep the stored secret, then the warning under a plain http address outside a
// private network.
//
// Parameters:
//   - cv: the canvas to draw on.
//   - rect: the dialog's box.
//   - look: how the dialog shows.
//   - keeping: the sign-in names of the fields that keep the stored secret while they are empty.
//   - pal: the styles to draw with.
func (s *Set) DrawNotes(cv *canvas.Canvas, rect *layout.Rect, look *kind.Look, keeping []string, pal *style.Palette) {
	for i, field := range look.Fields {
		control := look.Offset + i
		if slices.Contains(keeping, field.Name) && look.Focus != control && s.Input(field.Name).Empty() {
			form.DrawUnchanged(cv, rect, control, pal)
		}
	}

	for i, field := range look.Fields {
		control := look.Offset + i
		if field.Address && look.Focus != control && httpx.PlainPublic(s.Input(field.Name).Text()) {
			form.DrawPlainWarning(cv, rect, control, pal)
		}
	}
}
