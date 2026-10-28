// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package account

import (
	"github.com/nicholas-fedor/gofi/internal/signin"
	signindialog "github.com/nicholas-fedor/gofi/internal/ui/tui/dialog/signin"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/widget/form"
)

// Control returns the place in the focus order of a field, by its sign-in name or
// [NameControl], or of a button, as [Dialog.Click] and the dialog's [dialog.ControlZone] tags
// count. The button at the left goes by [TestControl], [SwitchControl], [CopyControl] or
// [RelinkControl], whichever the dialog shows. The others go by [CancelControl] and
// [ActionControl].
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

	for i, field := range d.shown().Fields {
		if field.Name == name {
			return d.offset() + i
		}
	}

	return -1
}

// buttonAt returns the place in the focus order of a button the shown method shows, by the name
// [Dialog.Control] takes: the button at the left, Cancel, and the action unless the method waits
// on a code outside an edit.
//
// Parameters:
//   - name: the button.
//
// Returns:
//   - int: the place.
//   - bool: whether the dialog shows the button.
func (d *Dialog) buttonAt(name string) (int, bool) {
	fields, method := d.fields(), d.shown()

	switch {
	case name == d.leftName():
		return fields + leftButton, true
	case name == CancelControl:
		return fields + cancelButton, true
	case name == ActionControl && (method.Code == nil || d.mode == modeEdit):
		return fields + actionButton, true
	default:
		return 0, false
	}
}

// leftName returns the name of the button at the left: Link again in the edit of a kind that
// relinks, Copy link beside a code that shows alone, the switch to the next method, or Test.
//
// Returns:
//   - string: the button's name, as [Dialog.Control] takes it.
func (d *Dialog) leftName() string {
	switch {
	case d.renames():
		return RelinkControl
	case d.alone():
		return CopyControl
	case d.shown().Switch != "":
		return SwitchControl
	default:
		return TestControl
	}
}

// renames reports whether the dialog is the edit of a kind that relinks, which shows the name
// alone and renames the source.
//
// Returns:
//   - bool: whether it is.
func (d *Dialog) renames() bool {
	return d.mode == modeEdit && d.kind.Relink != ""
}

// controls returns how many controls take focus: the fields, then the button at the left,
// Cancel, and the action unless the shown method waits on a code outside an edit.
//
// Returns:
//   - int: the count.
func (d *Dialog) controls() int {
	if d.shown().Code != nil && d.mode != modeEdit {
		return d.fields() + actionButton
	}

	return d.fields() + actionButton + 1
}

// fields returns how many fields the dialog shows: the shown method's, after the name in an
// edit.
//
// Returns:
//   - int: the count.
func (d *Dialog) fields() int {
	return d.offset() + len(d.shown().Fields)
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

// shown returns the method the dialog shows.
//
// Returns:
//   - *Method: the method.
func (d *Dialog) shown() *Method {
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
