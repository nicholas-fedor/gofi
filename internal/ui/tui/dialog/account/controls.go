// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package account

import (
	"github.com/nicholas-fedor/gofi/internal/signin"
	signindialog "github.com/nicholas-fedor/gofi/internal/ui/tui/dialog/signin"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/widget/form"
)

// Control returns the place in the focus order of a field, by its sign-in name or
// [NameControl], or of a button, by [TestControl], [CancelControl] or [ActionControl], as
// [Dialog.Click] and the dialog's [dialog.ControlZone] tags count.
//
// Parameters:
//   - name: the field or the button.
//
// Returns:
//   - int: the place, or -1 for a control the dialog has not.
func (d *Dialog) Control(name string) int {
	if name == NameControl && d.mode == modeEdit {
		return 0
	}

	if at, shown := d.buttonAt(name); shown {
		return at
	}

	for i, field := range d.open().Fields {
		if field.Name == name {
			return d.offset() + i
		}
	}

	return -1
}

// buttonAt returns the place in the focus order of a button the open method shows, by the name
// [Dialog.Control] takes: Test or the switch at the left, Cancel, and the action unless the
// method waits on a code outside an edit.
//
// Parameters:
//   - name: the button.
//
// Returns:
//   - int: the place.
//   - bool: whether the dialog shows the button.
func (d *Dialog) buttonAt(name string) (int, bool) {
	fields, method := d.fields(), d.open()

	switch {
	case name == TestControl && method.Switch == "", name == SwitchControl && method.Switch != "":
		return fields + leftButton, true
	case name == CancelControl:
		return fields + cancelButton, true
	case name == ActionControl && (method.Code == nil || d.mode == modeEdit):
		return fields + actionButton, true
	default:
		return 0, false
	}
}

// controls returns how many controls take focus: the fields, then the button at the left,
// Cancel, and the action unless the open method waits on a code outside an edit.
//
// Returns:
//   - int: the count.
func (d *Dialog) controls() int {
	if d.open().Code != nil && d.mode != modeEdit {
		return d.fields() + actionButton
	}

	return d.fields() + actionButton + 1
}

// fields returns how many fields the dialog shows: the open method's, after the name in an
// edit.
//
// Returns:
//   - int: the count.
func (d *Dialog) fields() int {
	return d.offset() + len(d.open().Fields)
}

// fill puts a source's address and user into the fields that take them.
//
// Parameters:
//   - src: the source.
func (d *Dialog) fill(src *signindialog.Source) {
	for i, name := range d.names {
		switch name {
		case signin.FieldURL:
			d.inputs[i] = form.NewInput(src.URL)
		case signin.FieldUser:
			d.inputs[i] = form.NewInput(src.User)
		default:
			// The other fields start empty.
		}
	}
}

// input returns the input of a field.
//
// Parameters:
//   - name: the field's sign-in name.
//
// Returns:
//   - *form.Input: the input, or nil for a field the kind has not.
func (d *Dialog) input(name string) *form.Input {
	for i, held := range d.names {
		if held == name {
			return &d.inputs[i]
		}
	}

	return nil
}

// open returns the open method.
//
// Returns:
//   - *Method: the method.
func (d *Dialog) open() *Method {
	return &d.kind.Methods[d.method]
}

// offset returns how many fields come before the method's: the name, in an edit.
//
// Returns:
//   - int: 1 in an edit, 0 otherwise.
func (d *Dialog) offset() int {
	if d.mode == modeEdit {
		return 1
	}

	return 0
}
