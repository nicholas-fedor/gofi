// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package account

import (
	"context"

	tea "charm.land/bubbletea/v2"

	"github.com/nicholas-fedor/gofi/internal/signin"
	"github.com/nicholas-fedor/gofi/internal/source"
	signindialog "github.com/nicholas-fedor/gofi/internal/ui/tui/dialog/signin"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/dialog/status"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/widget/dialog"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/widget/form"
)

// Accounts signs in to the sources the dialog asks for, adds them, signs in to them again and
// edits them, as the accounts manager does. Its calls run outside the update loop. Credentials go
// only to the secrets store, and a password outlives no call.
type Accounts interface {
	// Test signs in to a source of kind as adding it would, storing nothing.
	Test(ctx context.Context, kind, method string, in *signin.Inputs) (signin.Result, error)
	// Begin starts signing in to a new source of kind.
	Begin(ctx context.Context, kind, method string, in *signin.Inputs) (signin.Flow, error)
	// BeginAgain starts signing in to the source with key again.
	BeginAgain(ctx context.Context, key, method string, in *signin.Inputs) (signin.Flow, error)
	// Add finishes a sign-in Begin started, adds the source under a name no source has, and
	// registers its player.
	Add(ctx context.Context, kind string, flow signin.Flow) (source.Connection, signin.Result, error)
	// SignInAgain finishes a sign-in BeginAgain started and stores the new credentials for the
	// source with key.
	SignInAgain(ctx context.Context, key string, flow signin.Flow) (source.Connection, error)
	// Edit gives the source with key its new name and records the edit, signing in again when
	// the edit gives a secret.
	Edit(ctx context.Context, key, name, method string, in *signin.Inputs) (source.Connection, error)
	// TestEdit signs in to the source with key as the edit would, storing nothing.
	TestEdit(ctx context.Context, key, method string, in *signin.Inputs) (signin.Result, error)
}

// Deps is what the dialog calls outside itself.
type Deps struct {
	// Accounts signs in to the sources the dialog adds, signs in to again and edits.
	Accounts Accounts
	// Run turns work into a command that runs outside the update loop.
	Run func(fn func(ctx context.Context) tea.Msg) tea.Cmd
}

// Dialog adds a source of its kind, signs in to one again, or edits one: the kind's fields, the
// name first in an edit, the outcome of the last call, and the control in focus. A secret stays
// in its field only until a call takes it.
//
// A Dialog holds no lock, so only the update loop may use it. Its calls run outside the loop and
// hand their outcome back as messages for Land.
type Dialog struct {
	// deps signs in, adds and edits.
	deps Deps
	// key is the key of the source the dialog signs in to again or edits, or "" for an add.
	key string
	// title is the dialog's title.
	title string
	// action names the button that adds, signs in or saves.
	action string
	// kind declares the form.
	kind Kind
	// status is the status line.
	status form.Status
	// inputs hold the kind's fields, in its order.
	inputs []form.Input
	// name is the source's name, which only an edit shows.
	name form.Input
	// focus is the control in focus.
	focus form.Focus
	// gen numbers the calls, so the outcome of one the dialog no longer waits for is dropped.
	gen uint64
	// mode is what the dialog does.
	mode mode
	// busy reports whether an add, a sign-in or a save is in flight.
	busy bool
}

// mode is what a dialog does.
type mode int

// The modes.
const (
	// modeAdd adds a new source.
	modeAdd mode = iota + 1
	// modeSignIn signs in to a source again.
	modeSignIn
	// modeEdit edits a source.
	modeEdit
)

// The controls besides the fields, by the names [Dialog.Control] takes, and the name field of an
// edit.
const (
	// NameControl is an edit's Name field.
	NameControl = "name"
	// TestControl is the Test button.
	TestControl = "test"
	// CancelControl is the Cancel button.
	CancelControl = "cancel"
	// ActionControl is the button that adds, signs in or saves.
	ActionControl = "action"
)

// The buttons' places after the fields, in focus order.
const (
	// testButton is Test.
	testButton = iota
	// cancelButton is Cancel.
	cancelButton
	// actionButton adds, signs in or saves.
	actionButton
	// buttons is how many buttons follow the fields.
	buttons
)

// The dialog is an open dialog that names its blank rows.
var (
	_ dialog.Dialog    = (*Dialog)(nil)
	_ dialog.GapLister = (*Dialog)(nil)
)

// New returns the dialog that adds a source of kind, with its fields empty and the focus on the
// first.
//
// Parameters:
//   - deps: the accounts that sign in and add the source, and how their calls run.
//   - kind: the kind.
//
// Returns:
//   - *Dialog: the dialog.
func New(deps Deps, kind Kind) *Dialog {
	inputs := make([]form.Input, 0, len(kind.Fields))
	for _, field := range kind.Fields {
		if field.Secret {
			inputs = append(inputs, form.NewMaskedInput())
		} else {
			inputs = append(inputs, form.NewInput(""))
		}
	}

	dlg := &Dialog{
		deps: deps, kind: kind, key: "", title: kind.Title, action: signindialog.AddSourceCopy,
		status: form.Status{Text: "", Tone: form.ToneNone}, name: form.NewInput(""), inputs: inputs,
		focus: form.Focus{At: 0, Count: 0}, gen: 0, mode: modeAdd, busy: false,
	}

	dlg.focus.Count = dlg.controls()

	return dlg
}

// NewEdit returns the dialog that edits a source of kind: its name, address and user filled in,
// its secrets empty to keep the stored ones, and the focus on the name.
//
// Parameters:
//   - deps: the accounts that test and save the edit, and how their calls run.
//   - kind: the kind.
//   - src: the source, by key and name, with its address and user.
//
// Returns:
//   - *Dialog: the dialog.
func NewEdit(deps Deps, kind Kind, src *signindialog.Source) *Dialog {
	dlg := New(deps, kind)

	dlg.mode, dlg.key, dlg.title, dlg.action = modeEdit, src.Key, signindialog.EditTitleCopy+src.Name, dialog.SaveCopy
	dlg.name = form.NewInput(src.Name)
	dlg.fill(src)

	dlg.focus.Count = dlg.controls()

	return dlg
}

// NewSignIn returns the dialog that signs in to a source of kind again: its address and user
// filled in, and the focus on its first secret.
//
// Parameters:
//   - deps: the accounts that sign in, and how their calls run.
//   - kind: the kind.
//   - src: the source, by key and name, with its address and user.
//
// Returns:
//   - *Dialog: the dialog.
func NewSignIn(deps Deps, kind Kind, src *signindialog.Source) *Dialog {
	dlg := New(deps, kind)

	dlg.mode, dlg.key = modeSignIn, src.Key
	dlg.title, dlg.action = signindialog.Title(src.Name), signindialog.SignInCopy
	dlg.fill(src)

	for i, field := range kind.Fields {
		if field.Secret {
			dlg.focus.At = i

			break
		}
	}

	return dlg
}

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
	fields := d.fields()

	switch name {
	case NameControl:
		if d.mode == modeEdit {
			return 0
		}
	case TestControl:
		return fields + testButton
	case CancelControl:
		return fields + cancelButton
	case ActionControl:
		return fields + actionButton
	default:
		for i, field := range d.kind.Fields {
			if field.Name == name {
				return d.offset() + i
			}
		}
	}

	return -1
}

// Focus returns the control in focus.
//
// Returns:
//   - int: the control's place in the focus order.
func (d *Dialog) Focus() int {
	return d.focus.At
}

// Land takes in the outcome of the dialog's test, add, sign-in or save. An outcome the dialog no
// longer waits for is dropped.
//
// Parameters:
//   - msg: the message.
//
// Returns:
//   - tea.Cmd: nil, since the dialog starts nothing as a call ends.
//   - bool: whether the dialog closed, because its add, sign-in or save succeeded.
//   - bool: whether the message was the dialog's.
//
//nolint:nonamedreturns // Same-type returns need names.
func (d *Dialog) Land(msg tea.Msg) (cmd tea.Cmd, closed, ok bool) {
	current, mine := dialog.Claim(d, d.gen, msg)
	if !current {
		return nil, false, mine
	}

	switch msg := msg.(type) {
	case testedMsg:
		d.status = loginStatus(msg.err, &msg.found)

		return nil, false, true
	case signindialog.ServerAddedMsg:
		if d.mode == modeEdit {
			return nil, false, false
		}

		return nil, d.landed(msg.Err), true
	case signindialog.SourceEditedMsg:
		if d.mode != modeEdit {
			return nil, false, false
		}

		return nil, d.landed(msg.Err), true
	default:
		return nil, false, false
	}
}

// Release wipes the secrets, as the dialog closes.
func (d *Dialog) Release() {
	for i, field := range d.kind.Fields {
		if field.Secret {
			d.inputs[i].Wipe()
		}
	}
}

// Status returns the status line.
//
// Returns:
//   - form.Status: the status line.
func (d *Dialog) Status() form.Status {
	return d.status
}

// controls returns how many controls take focus: the fields, then Test, Cancel and the action.
//
// Returns:
//   - int: the count.
func (d *Dialog) controls() int {
	return d.fields() + buttons
}

// fields returns how many fields the dialog shows: the kind's, after the name in an edit.
//
// Returns:
//   - int: the count.
func (d *Dialog) fields() int {
	return d.offset() + len(d.kind.Fields)
}

// fill puts a source's address and user into the fields that take them.
//
// Parameters:
//   - src: the source.
func (d *Dialog) fill(src *signindialog.Source) {
	for i, field := range d.kind.Fields {
		switch field.Name {
		case signin.FieldURL:
			d.inputs[i] = form.NewInput(src.URL)
		case signin.FieldUser:
			d.inputs[i] = form.NewInput(src.User)
		default:
			// The other fields start empty.
		}
	}
}

// landed takes in the end of an add, a sign-in or a save.
//
// Parameters:
//   - err: the call's failure, or nil.
//
// Returns:
//   - bool: whether the dialog closes, because the call succeeded.
func (d *Dialog) landed(err error) bool {
	d.busy = false

	if err == nil {
		return true
	}

	d.status = status.Failed(err)

	return false
}

// offset returns how many fields come before the kind's: the name, in an edit.
//
// Returns:
//   - int: 1 in an edit, 0 otherwise.
func (d *Dialog) offset() int {
	if d.mode == modeEdit {
		return 1
	}

	return 0
}
