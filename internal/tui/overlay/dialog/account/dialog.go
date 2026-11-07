// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package account

import (
	"context"
	"errors"
	"time"

	tea "charm.land/bubbletea/v2"

	"github.com/nicholas-fedor/gofi/internal/accounts"
	"github.com/nicholas-fedor/gofi/internal/signin"
	"github.com/nicholas-fedor/gofi/internal/tui/components/box"
	"github.com/nicholas-fedor/gofi/internal/tui/components/caption"
	"github.com/nicholas-fedor/gofi/internal/tui/components/form"
	"github.com/nicholas-fedor/gofi/internal/tui/overlay/dialog"
	signindialog "github.com/nicholas-fedor/gofi/internal/tui/overlay/dialog/signin"
)

// Dialog adds a source of its kind. It also signs in to one again or edits one. It holds the shown
// method's fields, with the name first in an edit. It also holds the code a method's sign-in waits
// on, the outcome of the last call and the control in focus. A secret stays in its field only
// until a call takes it. The wait for a code's approval stops when the dialog closes, or when the
// method or an address changes.
//
// A Dialog holds no lock, so only the update loop may use it. Its calls run outside the loop and
// hand their outcome back as messages for Land.
type Dialog struct {
	// deps signs in, adds and edits.
	deps Deps
	// expires is when the code stops being valid, or zero when the service did not say.
	expires time.Time
	// flow is the sign-in whose code shows, or nil.
	flow signin.Flow
	// cancel stops the wait for a code's approval, or is nil while none runs.
	cancel context.CancelFunc
	// pick records the option chosen, or is nil while no options are offered.
	pick func(index int) error
	// own is the kind's own form, which an add or an edit shows in place of the fields, or nil.
	own formHook
	// src is the source the dialog signs in to again or edits, as it opened on it, or nil for an
	// add.
	src *signindialog.Source
	// key is the key of the source the dialog signs in to again or edits, or "" for an add.
	key string
	// added is the name the source an add's code or browser sign-in adds takes, as the accounts
	// manager gave it when the sign-in started, or "" for one named after its sign-in.
	added string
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
	// paste is the wait of a method whose sign-in waits for the browser.
	paste pasteState
	// focus is the control in focus.
	focus form.Focus
	// gen numbers the calls, so the outcome of one the dialog stopped waiting for is dropped.
	gen uint64
	// method is the place of the shown method among the kind's.
	method int
	// signsIn is the place among the kind's methods of the method the source signs in with, or -1
	// when the dialog does not know it.
	signsIn int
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
	// PasteControl is the field the browser's address is pasted in, which the wait for the
	// browser shows.
	PasteControl = "paste"
	// TestControl is the Test button, which a method shows at the left unless its switch takes its
	// place.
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

// actionButtons is the most buttons the dialog shows below its fields: Test and the switch at the
// left, Cancel and the action.
const actionButtons = 4

// The dialog is an open dialog that names its blank rows and draws its own form's menus over
// itself.
var (
	_ dialog.Dialog  = (*Dialog)(nil)
	_ box.GapLister  = (*Dialog)(nil)
	_ box.OverDrawer = (*Dialog)(nil)
)

// New returns the dialog that adds a source of kind, with its fields empty and the focus on the
// first, or with the kind's own form.
//
// Parameters:
//   - deps: the accounts that sign in and add the source, and how their calls run.
//   - kind: the kind.
//
// Returns:
//   - *Dialog: the dialog.
func New(deps Deps, kind Kind) *Dialog {
	dlg := newDialog(deps, kind)
	dlg.useForm(nil)

	return dlg
}

// NewEdit returns the dialog that edits a source of kind. It opens on the method the source signs
// in with, when the kind has it. Its name, address and user are filled in, and its secrets are
// empty to keep the stored ones. The focus is on the name. A kind with a form of its own shows
// that form instead, filled in from the source.
//
// Parameters:
//   - deps: the accounts that test and save the edit, and how their calls run.
//   - kind: the kind.
//   - src: the source, by key and name, with its address, user and sign-in method.
//
// Returns:
//   - *Dialog: the dialog.
func NewEdit(deps Deps, kind Kind, src *signindialog.Source) *Dialog {
	dlg := newDialog(deps, kind)

	dlg.mode, dlg.key, dlg.title, dlg.action = modeEdit, src.Key, signindialog.EditTitleCopy+src.Name, box.SaveCopy
	dlg.src = new(*src)
	dlg.name, dlg.stored, dlg.was = form.NewInput(src.Name), src.User, src.Name
	dlg.openOn(src.Method)
	dlg.fill(src)
	dlg.useForm(src)

	dlg.focus.Count = dlg.controls()

	return dlg
}

// NewSignIn returns the dialog that signs in to a source of kind again: on the method the source
// signs in with, when the kind has it, with its address and user filled in, and the focus on its
// first secret.
//
// Parameters:
//   - deps: the accounts that sign in, and how their calls run.
//   - kind: the kind.
//   - src: the source, by key and name, with its address, user and sign-in method.
//
// Returns:
//   - *Dialog: the dialog.
func NewSignIn(deps Deps, kind Kind, src *signindialog.Source) *Dialog {
	dlg := newDialog(deps, kind)

	dlg.mode, dlg.key, dlg.action = modeSignIn, src.Key, signindialog.SignInCopy
	dlg.src = new(*src)
	dlg.openOn(src.Method)
	dlg.fill(src)

	// A code that shows alone keeps the kind's title, as its board does, unless the kind names
	// the source in the title.
	if !dlg.alone() || kind.TitlesSignIn {
		dlg.title = signindialog.Title(src.Name)
	}

	dlg.focus.Count = dlg.controls()

	for i, field := range dlg.shown().Fields {
		if field.Secret {
			dlg.focus.At = i

			break
		}
	}

	// A sign-in that waits for the browser signs in again with what the source keeps, so its
	// wait shows from the start.
	if dlg.shown().Paste != nil {
		dlg.paste.shown = true
		dlg.focus = form.Focus{At: 0, Count: dlg.controls()}
	}

	return dlg
}

// newDialog returns the dialog that adds a source of kind, with its fields empty, the focus on
// the first, and no form of the kind's own.
//
// Parameters:
//   - deps: the accounts the dialog calls, and how their calls run.
//   - kind: the kind.
//
// Returns:
//   - *Dialog: the dialog.
func newDialog(deps Deps, kind Kind) *Dialog {
	kind = withDeclaration(deps.Accounts, kind)

	fields := kind.fields()
	names := make([]string, 0, len(fields))
	inputs := make([]form.Input, 0, len(fields))

	for _, field := range fields {
		names = append(names, field.Name)

		if field.Secret && !field.Visible {
			inputs = append(inputs, form.NewMaskedInput())
		} else {
			inputs = append(inputs, form.NewInput(""))
		}
	}

	dlg := &Dialog{
		expires: time.Time{}, deps: deps, cancel: nil, pick: nil, own: nil, src: nil, flow: nil, kind: kind, key: "",
		title: kind.Title, action: caption.AddSourceLabel, code: "", stored: "", was: "", added: "",
		status: form.Status{Text: "", Tone: form.ToneNone}, name: form.NewInput(""), names: names,
		inputs: inputs, choices: nil, focus: form.Focus{At: 0, Count: 0}, gen: 0, method: 0, signsIn: -1, choice: 0,
		mode: modeAdd, busy: false, paste: newPasteState(),
	}

	dlg.focus.Count = dlg.controls()

	return dlg
}

// Focus returns the control in focus.
//
// Returns:
//   - int: the control's place in the focus order.
func (d *Dialog) Focus() int {
	return d.focus.At
}

// Land takes in the outcome of the dialog's test, add, sign-in or save. An outcome the dialog
// stopped waiting for is dropped.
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
	if d.ownLanded(msg) {
		return nil, false, true
	}

	current, mine := dialog.Claim(d, d.callGen(msg), msg)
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
	case pastedMsg:
		return d.pasted(&msg), false, true
	case signindialog.ServerAddedMsg, signindialog.SourceEditedMsg, signindialog.SourceRenamedMsg:
		return d.landed(msg)
	default:
		return nil, false, false
	}
}

// Open starts what the dialog starts as it opens, which is one of these:
//   - what the kind's own form starts.
//   - the sign-in of a method that waits on a code and needs nothing typed, so the code shows as
//     soon as the service gives it.
//   - the sign-in again of a method that waits for the browser, which signs in with what the
//     source keeps.
//
// Returns:
//   - tea.Cmd: the own form's lookups, or the start, which delivers a startedMsg, or nil for a
//     dialog that starts nothing.
func (d *Dialog) Open() tea.Cmd {
	if d.own != nil {
		return d.own.Open()
	}

	method := d.shown()
	if !d.paste.shown && (d.mode == modeEdit || method.Code == nil || len(method.Fields) > 0) {
		return nil
	}

	return d.start()
}

// Release runs as the dialog closes. It stops the wait for a code's approval and drops a sign-in
// the dialog still holds. It wipes the secrets.
func (d *Dialog) Release() {
	d.closeFlow()
	d.stopWait()
	d.wipe()
	d.paste.address.Wipe()

	if d.own != nil {
		d.own.Release()
	}
}

// Status returns the status line.
//
// Returns:
//   - form.Status: the status line.
func (d *Dialog) Status() form.Status {
	return d.status
}

// callGen returns the number of the call the dialog waits for that an outcome would answer: the
// paste's for a pasted address, and the dialog's own for any other.
//
// Parameters:
//   - msg: the outcome.
//
// Returns:
//   - uint64: the number.
func (d *Dialog) callGen(msg tea.Msg) uint64 {
	if _, pasted := msg.(pastedMsg); pasted {
		return d.paste.gen
	}

	return d.gen
}

// landed takes in the end of an add or a sign-in outside an edit, or of a save or a rename in an
// edit. A success closes the dialog. A wait the dialog stopped itself changes nothing. A closed
// secrets store hands over to the flow that opens it. Any other failure says why and stops the
// sign-in. A new source that waits for the browser, or the kind's own form, goes back to its form.
//
// Parameters:
//   - msg: the end, a [signindialog.ServerAddedMsg], a [signindialog.SourceEditedMsg] or a
//     [signindialog.SourceRenamedMsg].
//
// Returns:
//   - cmd: the ask for the secrets store, or nil.
//   - closed: whether the dialog closes, because the call succeeded.
//   - ok: whether the end was of the dialog's mode's call.
//
//nolint:nonamedreturns // Same-type returns need names.
func (d *Dialog) landed(msg tea.Msg) (cmd tea.Cmd, closed, ok bool) {
	edit, known, err := endOf(msg)
	if !known || edit != (d.mode == modeEdit) {
		return nil, false, false
	}

	d.busy = false

	switch {
	case err == nil:
		return nil, true, true
	case errors.Is(err, context.Canceled):
		return nil, false, true
	case accounts.StoreClosed(err):
		return d.handOver(err), false, true
	default:
		d.failed(d.kind.Word(err))

		return nil, false, true
	}
}
