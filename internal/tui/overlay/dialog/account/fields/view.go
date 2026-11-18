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
// Each field takes a row of its own, as wide as it declares or the rest of the row, unless it
// shares the row of the field before it. A method with fewer rows of fields than the dialog's box
// has room for leaves the rest blank.
//
// Parameters:
//   - cv: the canvas to draw on.
//   - rect: the dialog's box.
//   - look: how the dialog shows.
//   - pal: the styles to draw with.
func (s *Set) Draw(cv *canvas.Canvas, rect *layout.Rect, look *kind.Look, pal *style.Palette) {
	shown := s.shown(look)

	for form.Rows(shown) < look.Rows {
		shown = append(shown, form.Field{Tag: nil, Input: nil, Label: "", Width: 0, Focused: false, Beside: false})
	}

	form.Draw(cv, rect, shown, &look.Status, look.Left, look.Right, pal)
}

// Rows returns how many rows of a form fields take, each a row of its own unless it shares the
// row of the field before it.
//
// Parameters:
//   - fields: the fields.
//
// Returns:
//   - int: the rows, as [form.Rows] counts them.
func Rows(fields []kind.Field) int {
	return form.Rows(formFields(nil, fields, nil, 0, -1))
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
	places := form.Places(rect, s.shown(look))

	for i, field := range look.Fields {
		control := look.Offset + i
		if slices.Contains(keeping, field.Name) && look.Focus != control && s.Input(field.Name).Empty() {
			form.DrawUnchanged(cv, &places[control], pal)
		}
	}

	for i, field := range look.Fields {
		control := look.Offset + i
		if field.Address && look.Focus != control && httpx.PlainPublic(s.Input(field.Name).Text()) {
			form.DrawPlainWarning(cv, &places[control], pal)
		}
	}
}

// shown returns the fields the form shows, as the form draws them: an edit's Name, then the
// method's fields with their inputs, each tagged with its place in the focus order.
//
// Parameters:
//   - look: how the dialog shows.
//
// Returns:
//   - []form.Field: the fields.
func (s *Set) shown(look *kind.Look) []form.Field {
	return formFields(look.Name, look.Fields, s.Input, look.Offset, look.Focus)
}

// formFields returns fields as a form draws them, after name when an edit shows it.
//
// Parameters:
//   - name: an edit's Name field, or nil.
//   - fields: the method's fields.
//   - input: returns a field's input, or is nil for fields whose inputs do not matter, such as
//     for counting their rows.
//   - offset: how many fields come before the method's.
//   - focus: the control in focus.
//
// Returns:
//   - []form.Field: the fields.
func formFields(
	name *form.Input, fields []kind.Field, input func(name string) *form.Input, offset, focus int,
) []form.Field {
	shown := make([]form.Field, 0, offset+len(fields))
	if name != nil {
		shown = append(shown, form.Field{
			Tag: dialog.ControlZone{Index: 0}, Input: name, Label: form.NameCopy, Width: 0, Focused: focus == 0,
			Beside: false,
		})
	}

	for i, field := range fields {
		control := offset + i

		shown = append(shown, form.Field{
			Tag: dialog.ControlZone{Index: control}, Input: nil, Label: field.Label, Width: field.Width,
			Focused: focus == control, Beside: field.Beside,
		})

		if input != nil {
			shown[len(shown)-1].Input = input(field.Name)
		}
	}

	return shown
}
