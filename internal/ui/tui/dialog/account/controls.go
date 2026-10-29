// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package account

import (
	"slices"

	"github.com/nicholas-fedor/gofi/internal/signin"
	signindialog "github.com/nicholas-fedor/gofi/internal/ui/tui/dialog/signin"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/widget/form"
)

// Control returns the place in the focus order of a field or a button, as [Dialog.Click] and the
// dialog's [dialog.ControlZone] tags count. A field goes by its sign-in name, [NameControl] or
// [PasteControl]. The button at the left goes by [TestControl], [SwitchControl], [CopyControl] or
// [RelinkControl], whichever the dialog shows. The others go by [CancelControl] and
// [ActionControl].
//
// Parameters:
//   - name: the field or the button.
//
// Returns:
//   - int: the place, or -1 for a control the dialog has not.
func (d *Dialog) Control(name string) int {
	if (name == NameControl && d.offset() == 1) || (name == PasteControl && d.paste.shown) {
		return 0
	}

	if at, shown := d.buttonAt(name); shown {
		return at
	}

	for i, field := range d.formFields() {
		if field.Name == name {
			return d.offset() + i
		}
	}

	return -1
}

// buttonAt returns the place in the focus order of a button the dialog shows, by the name
// [Dialog.Control] takes.
//
// Parameters:
//   - name: the button.
//
// Returns:
//   - int: the place.
//   - bool: whether the dialog shows the button.
func (d *Dialog) buttonAt(name string) (int, bool) {
	at := slices.Index(d.buttons(), name)
	if at < 0 {
		return 0, false
	}

	return d.fields() + at, true
}

// buttons returns the names of the buttons the dialog shows, in focus order after the fields.
// They are the button at the left when there is one, Cancel and the action. The action is left
// out when any of these holds:
//   - the shown method waits on a code outside an edit.
//   - its code shows alone.
//   - the wait for the browser shows.
//
// Returns:
//   - []string: the names, as [Dialog.Control] takes them.
func (d *Dialog) buttons() []string {
	if d.paste.shown {
		return []string{CopyControl, CancelControl}
	}

	names := make([]string, 0, actionButtons)
	if left := d.leftName(); left != "" {
		names = append(names, left)
	}

	names = append(names, CancelControl)
	if !d.alone() && (d.shown().Code == nil || d.mode == modeEdit) {
		names = append(names, ActionControl)
	}

	return names
}

// leftName returns the name of the button at the left, or "" for none. It is one of these:
//   - Copy link beside a code that shows alone or the wait for the browser.
//   - Link again in the edit that renames a kind that relinks.
//   - none in the edit that renames a kind that does not relink.
//   - none in the form of a method whose sign-in waits for the browser, which a test would sign
//     in to.
//   - the switch to the next method.
//   - Test.
//
// Returns:
//   - string: the button's name, as [Dialog.Control] takes it, or "".
func (d *Dialog) leftName() string {
	switch {
	case d.paste.shown:
		return CopyControl
	case d.renames() && d.kind.Relink != "":
		return RelinkControl
	case d.renames():
		return ""
	case d.alone():
		return CopyControl
	case d.shown().Paste != nil:
		return ""
	case d.shown().Switch != "":
		return SwitchControl
	default:
		return TestControl
	}
}

// renames reports whether the dialog is the edit of a kind that renames, which shows the name
// alone and renames the source.
//
// Returns:
//   - bool: whether it is.
func (d *Dialog) renames() bool {
	return d.mode == modeEdit && d.kind.Renames
}

// controls returns how many controls take focus: the fields, then the buttons.
//
// Returns:
//   - int: the count.
func (d *Dialog) controls() int {
	return d.fields() + len(d.buttons())
}

// fields returns how many fields the dialog shows: the form's, after the name in an edit, or the
// address field of the wait for the browser.
//
// Returns:
//   - int: the count.
func (d *Dialog) fields() int {
	if d.paste.shown {
		return 1
	}

	return d.offset() + len(d.formFields())
}

// formFields returns the shown method's fields as the form shows them, or none in the edit that
// renames and while the wait for the browser shows.
//
// Returns:
//   - []Field: the fields.
func (d *Dialog) formFields() []Field {
	if d.renames() || d.paste.shown {
		return nil
	}

	return d.shown().Fields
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

// offset returns how many fields come before the method's: the name, in an edit, unless its code
// shows alone.
//
// Returns:
//   - int: 1 in an edit with its name shown, 0 otherwise.
func (d *Dialog) offset() int {
	if d.mode == modeEdit && !d.alone() {
		return 1
	}

	return 0
}
