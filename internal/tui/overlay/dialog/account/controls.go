// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package account

import (
	"slices"

	"github.com/nicholas-fedor/gofi/internal/signin"
	"github.com/nicholas-fedor/gofi/internal/tui/overlay/dialog/account/kind"
)

// The controls besides the fields, by the names [Dialog.Control] takes, and the name field of an
// edit.
const (
	// nameControl is an edit's Name field.
	nameControl = "name"
	// pasteControl is the field the browser's address is pasted in, which the wait for the
	// browser shows.
	pasteControl = "paste"
	// TestControl is the Test button, which a method shows at the left unless its switch takes its
	// place.
	TestControl = "test"
	// CopyControl is the Copy link button, which a code that shows alone shows at the left.
	CopyControl = "copy"
	// relinkControl is the button at the left of the edit of a kind that relinks.
	relinkControl = "relink"
	// switchControl is the button at the left that switches to the next method.
	switchControl = "switch"
	// CancelControl is the Cancel button.
	CancelControl = "cancel"
	// ActionControl is the button that adds, signs in or saves.
	ActionControl = "action"
	// DoneControl is the Done button, which closes the dialog once it names the account a link
	// linked.
	DoneControl = "done"
	// RemoveControl is the Remove button, which a dialog over a target that removes shows at the
	// left.
	RemoveControl = "remove"
)

// actionButtons is the most buttons the dialog shows below its fields: Test and the switch at the
// left, Cancel and the action.
const actionButtons = 4

// Control returns the place in the focus order of a field or a button, as [Dialog.Click] and the
// dialog's [dialog.ControlZone] tags count. A field goes by its sign-in name, by "name" for an
// edit's Name or by "paste" for the address the browser ended on. The buttons at the left go by
// [TestControl], "switch", [CopyControl], "relink" or [RemoveControl], whichever the dialog shows.
// The others go by [CancelControl], [ActionControl] and [DoneControl].
//
// Parameters:
//   - name: the field or the button.
//
// Returns:
//   - int: the place, or -1 for a control the dialog has not.
func (d *Dialog) Control(name string) int {
	if (name == nameControl && d.offset() == 1) || (name == pasteControl && d.pastes()) {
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
// They are the buttons at the left, Cancel and the action. The action is left out when any of
// these holds:
//   - the shown method waits on a code outside an edit.
//   - its code shows alone.
//   - the wait for the browser or for the user on a page shows.
//
// Once the dialog names the account a link linked, Done alone shows.
//
// Returns:
//   - []string: the names, as [Dialog.Control] takes them.
func (d *Dialog) buttons() []string {
	switch {
	case d.linked:
		return []string{DoneControl}
	case d.paste.Shown():
		return []string{CopyControl, CancelControl}
	default:
	}

	names := make([]string, 0, actionButtons)

	names = append(names, d.leftNames()...)
	names = append(names, CancelControl)

	if !d.alone() && (d.shown().Code == nil || d.mode == modeEdit) {
		names = append(names, ActionControl)
	}

	return names
}

// leftNames returns the names of the buttons at the left, in focus order. They are one of these:
//   - Copy link beside a code that shows alone, the wait for the browser or the wait for the user
//     on a page.
//   - Link again in the edit that renames a kind that relinks.
//   - none in the edit that renames a kind that does not relink.
//   - Remove over a target that removes, and none over any other target, which tests no sign-in.
//   - the shown method's own, as [kind.Method] lays them out.
//
// Returns:
//   - []string: the buttons' names, as [Dialog.Control] takes them, or nil.
func (d *Dialog) leftNames() []string {
	switch {
	case d.paste.Shown(), d.alone():
		return []string{CopyControl}
	case d.renames() && d.kind.Decl.Relink:
		return []string{relinkControl}
	case d.deps.Target != nil && d.deps.Target.Remove != nil:
		return []string{RemoveControl}
	case d.renames(), d.deps.Target != nil:
		return nil
	default:
		return leftNames(d.shown())
	}
}

// renames reports whether the dialog is the edit of a kind that renames, which shows the name
// alone and renames the source.
//
// Returns:
//   - bool: whether it is.
func (d *Dialog) renames() bool {
	return d.mode == modeEdit && d.kind.Decl.Renames
}

// controls returns how many controls take focus: the fields, then the buttons.
//
// Returns:
//   - int: the count.
func (d *Dialog) controls() int {
	return d.fields() + len(d.buttons())
}

// fields returns how many fields the dialog shows: the form's, after the name in an edit, or the
// address field of the wait for the browser. The wait for the user on a page and the account a
// link linked show none.
//
// Returns:
//   - int: the count.
func (d *Dialog) fields() int {
	switch {
	case d.pastes():
		return 1
	case d.linked, d.paste.Shown():
		return 0
	default:
		return d.offset() + len(d.formFields())
	}
}

// pastes reports whether the wait for the browser shows with its field the address it ended on is
// pasted in, which the wait for the user on a page has not.
//
// Returns:
//   - bool: whether it does.
func (d *Dialog) pastes() bool {
	return d.paste.Shown() && d.shown().Paste != nil
}

// formFields returns the shown method's fields as the form shows them, or none in the edit that
// renames and while the wait for the browser shows.
//
// Returns:
//   - []kind.Field: the fields.
func (d *Dialog) formFields() []kind.Field {
	if d.renames() || d.paste.Shown() {
		return nil
	}

	return d.shown().Fields
}

// openOn shows the kind's method named method, and records it as the one the source signs in
// with. A kind without such a method keeps its first.
//
// Parameters:
//   - method: the method the source signs in with, or "" when it is not known.
func (d *Dialog) openOn(method string) {
	at := slices.IndexFunc(d.kind.Methods, func(m kind.Method) bool { return m.Name == method })
	if at < 0 {
		return
	}

	d.method, d.signsIn = at, at
}

// keepsStored reports whether the edit keeps the stored secret of a kept field left empty. It does
// on the method the source signs in with, and on any method when the dialog does not know which
// that is. A switch to another method needs that method's secret.
//
// Returns:
//   - bool: whether it keeps it.
func (d *Dialog) keepsStored() bool {
	return d.mode == modeEdit && (d.signsIn < 0 || d.method == d.signsIn)
}

// rule returns what the kind declares of a field of the shown method, such as whether an edit
// needs it. A source's kind declares it through the accounts, and a kind that is no source
// through its target's methods.
//
// Parameters:
//   - name: the field's sign-in name.
//
// Returns:
//   - signin.Field: the field's declaration, or the zero Field for one the kind declares none of.
func (d *Dialog) rule(name string) signin.Field {
	var methods []signin.Method

	switch {
	case d.kind.Decl != nil:
		methods = d.kind.Decl.Methods
	case d.deps.Target != nil:
		methods = d.deps.Target.Methods
	default:
	}

	method, err := signin.MethodNamed(methods, d.shown().Name)
	if err == nil {
		for _, field := range method.Fields {
			if field.Name == name {
				return field
			}
		}
	}

	return signin.Field{Name: name, Label: "", Secret: false, Optional: false, EditRequired: false, Kept: false}
}

// shown returns the method the dialog shows.
//
// Returns:
//   - *kind.Method: the method.
func (d *Dialog) shown() *kind.Method {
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

// leftNames returns the names of the buttons at the left of a method's form, in focus order.
//
// They are one of these:
//   - none for a method whose sign-in waits for the browser or for the user on a page, which a
//     test would sign in to.
//   - Test, then the switch to the next method, for a method whose switch shows beside Test.
//   - the switch to the next method.
//   - Test.
//
// Parameters:
//   - method: the method.
//
// Returns:
//   - []string: the buttons' names, as [Dialog.Control] takes them, or nil.
func leftNames(method *kind.Method) []string {
	switch {
	case method.Paste != nil, method.Page != nil:
		return nil
	case method.Switch != "" && method.BesideTest:
		return []string{TestControl, switchControl}
	case method.Switch != "":
		return []string{switchControl}
	default:
		return []string{TestControl}
	}
}
