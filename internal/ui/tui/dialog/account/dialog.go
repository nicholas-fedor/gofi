// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package account

import (
	"context"
	"errors"
	"time"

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
	// EditSignIn finishes a sign-in BeginAgain started, then gives the source with key its new
	// name and the new credentials.
	EditSignIn(ctx context.Context, key, name string, flow signin.Flow) (source.Connection, error)
	// RenameSource gives the source with key a new name, keeping its credentials.
	RenameSource(ctx context.Context, key, name string) (source.Connection, error)
}

// Deps is what the dialog calls outside itself.
type Deps struct {
	// Parent is the context the waits for a code's approval derive from.
	Parent context.Context //nolint:containedctx // The dialog's waits derive from the TUI's lifetime.
	// Accounts signs in to the sources the dialog adds, signs in to again and edits.
	Accounts Accounts
	// Run turns work into a command that runs outside the update loop.
	Run func(fn func(ctx context.Context) tea.Msg) tea.Cmd
	// Now reads the clock a code's countdown counts with. Only a code the service says expires
	// reads it.
	Now func() time.Time
}

// Dialog adds a source of its kind, signs in to one again, or edits one: the shown method's
// fields, the name first in an edit, the code a method's sign-in waits on, the outcome of the
// last call, and the control in focus. A secret stays in its field only until a call takes it,
// and the wait for a code's approval stops when the dialog closes, the method changes or an
// address changes.
//
// A Dialog holds no lock, so only the update loop may use it. Its calls run outside the loop and
// hand their outcome back as messages for Land.
type Dialog struct {
	// expires is when the code stops being valid, or zero when the service did not say.
	expires time.Time
	// deps signs in, adds and edits.
	deps Deps
	// flow is the sign-in whose code shows, or nil.
	flow signin.Flow
	// cancel stops the wait for a code's approval, or is nil while none runs.
	cancel context.CancelFunc
	// pick records the option chosen, or is nil while no options are offered.
	pick func(index int) error
	// key is the key of the source the dialog signs in to again or edits, or "" for an add.
	key string
	// title is the dialog's title.
	title string
	// action names the button that adds, signs in or saves.
	action string
	// code is the code the shown method's sign-in waits on, or "".
	code string
	// stored is the user the edited source signs in as, or "" outside an edit.
	stored string
	// was is the edited source's name as the dialog opened, or "" outside an edit.
	was string
	// status is the status line.
	status form.Status
	// names are the sign-in names of the inputs, in the order of the kind's fields.
	names []string
	// inputs hold the kind's fields, in the order of its fields.
	inputs []form.Input
	// choices are the options the approval offers to choose from, or nil while none show.
	choices []string
	// name is the source's name, which only an edit shows.
	name form.Input
	// kind declares the form.
	kind Kind
	// focus is the control in focus.
	focus form.Focus
	// gen numbers the calls, so the outcome of one the dialog no longer waits for is dropped.
	gen uint64
	// method is the place of the shown method among the kind's.
	method int
	// choice is the option chosen among choices.
	choice int
	// mode is what the dialog does.
	mode mode
	// busy reports whether an add, a sign-in, a start or a save is in flight.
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
	// TestControl is the Test button, which a method without a switch shows at the left.
	TestControl = "test"
	// CopyControl is the Copy link button, which a code that shows alone shows at the left.
	CopyControl = "copy"
	// RelinkControl is the button at the left of the edit of a kind that relinks.
	RelinkControl = "relink"
	// SwitchControl is the button at the left that switches to the next method.
	SwitchControl = "switch"
	// CancelControl is the Cancel button.
	CancelControl = "cancel"
	// ActionControl is the button that adds, signs in or saves.
	ActionControl = "action"
)

// The buttons' places after the fields, in focus order.
const (
	// leftButton is Test, or the switch to the next method.
	leftButton = iota
	// cancelButton is Cancel.
	cancelButton
	// actionButton adds, signs in or saves. A method that waits on a code shows it in an edit
	// alone, as Save.
	actionButton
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
	fields := kind.fields()
	names := make([]string, 0, len(fields))
	inputs := make([]form.Input, 0, len(fields))

	for _, field := range fields {
		names = append(names, field.Name)

		if field.Secret {
			inputs = append(inputs, form.NewMaskedInput())
		} else {
			inputs = append(inputs, form.NewInput(""))
		}
	}

	dlg := &Dialog{
		expires: time.Time{}, deps: deps, cancel: nil, pick: nil, flow: nil, kind: kind, key: "",
		title: kind.Title, action: signindialog.AddSourceCopy, code: "", stored: "", was: "",
		status: form.Status{Text: "", Tone: form.ToneNone}, name: form.NewInput(""), names: names,
		inputs: inputs, choices: nil, focus: form.Focus{At: 0, Count: 0}, gen: 0, method: 0, choice: 0,
		mode: modeAdd, busy: false,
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
	dlg.name, dlg.stored, dlg.was = form.NewInput(src.Name), src.User, src.Name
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

	dlg.mode, dlg.key, dlg.action = modeSignIn, src.Key, signindialog.SignInCopy
	dlg.fill(src)

	// A code that shows alone keeps the kind's title, as its board does.
	if !dlg.alone() {
		dlg.title = signindialog.Title(src.Name)
	}

	for i, field := range dlg.shown().Fields {
		if field.Secret {
			dlg.focus.At = i

			break
		}
	}

	return dlg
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
//   - tea.Cmd: the sign-in's next call, such as the wait for approval, the countdown's tick or
//     the add of the option chosen, or nil.
//   - bool: whether the dialog closed, because its add, sign-in or save succeeded.
//   - bool: whether the message was the dialog's.
//
//nolint:nonamedreturns // Same-type returns need names.
func (d *Dialog) Land(msg tea.Msg) (cmd tea.Cmd, closed, ok bool) {
	current, mine := dialog.Claim(d, d.gen, msg)
	if !current {
		dropStart(msg)

		return nil, false, mine
	}

	switch msg := msg.(type) {
	case testedMsg:
		d.status = loginStatus(msg.err, &msg.found)

		return nil, false, true
	case startedMsg:
		return d.started(&msg), false, true
	case approvedMsg:
		return d.approved(&msg), false, true
	case tickMsg:
		return d.tick(), false, true
	case signindialog.ServerAddedMsg, signindialog.SourceEditedMsg:
		closed, ok = d.landed(msg)

		return nil, closed, ok
	default:
		return nil, false, false
	}
}

// Open starts, as the dialog opens, the sign-in of a method that waits on a code and needs
// nothing typed, so the code shows as soon as the service gives it.
//
// Returns:
//   - tea.Cmd: the start, which delivers a startedMsg, or nil for a dialog that starts nothing.
func (d *Dialog) Open() tea.Cmd {
	method := d.shown()
	if d.mode == modeEdit || method.Code == nil || len(method.Fields) > 0 {
		return nil
	}

	return d.start()
}

// Release stops the wait for a code's approval, drops a sign-in the dialog still holds, and
// wipes the secrets, as the dialog closes.
func (d *Dialog) Release() {
	d.closeFlow()
	d.stopWait()
	d.wipe()
}

// Status returns the status line.
//
// Returns:
//   - form.Status: the status line.
func (d *Dialog) Status() form.Status {
	return d.status
}

// landed takes in the end of an add or a sign-in, outside an edit, or of a save, in an edit. A
// success closes the dialog. A wait the dialog stopped itself changes nothing. A failure stops
// the wait and says why.
//
// Parameters:
//   - msg: the end, a [signindialog.ServerAddedMsg] or a [signindialog.SourceEditedMsg].
//
// Returns:
//   - bool: whether the dialog closes, because the call succeeded.
//   - bool: whether the end was of the dialog's mode's call.
//
//nolint:nonamedreturns // Same-type returns need names.
func (d *Dialog) landed(msg tea.Msg) (closed, ok bool) {
	var err error

	switch msg := msg.(type) {
	case signindialog.ServerAddedMsg:
		if d.mode == modeEdit {
			return false, false
		}

		err = msg.Err
	case signindialog.SourceEditedMsg:
		if d.mode != modeEdit {
			return false, false
		}

		err = msg.Err
	default:
		return false, false
	}

	d.busy = false

	switch {
	case err == nil:
		return true, true
	case errors.Is(err, context.Canceled):
		return false, true
	default:
		d.stopWait()

		d.status = status.Failed(err)

		return false, true
	}
}
