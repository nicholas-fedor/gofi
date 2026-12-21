// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package account

import (
	"cmp"
	"context"
	"errors"
	"strings"

	tea "charm.land/bubbletea/v2"

	"github.com/nicholas-fedor/gofi/internal/accounts"
	"github.com/nicholas-fedor/gofi/internal/signin"
	"github.com/nicholas-fedor/gofi/internal/tui/components/form"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/ask"
	"github.com/nicholas-fedor/gofi/internal/tui/overlay/dialog/account/kind"
	"github.com/nicholas-fedor/gofi/internal/tui/overlay/dialog/status"
)

// submit starts the dialog's action, which is an add, a sign-in again, or a save. It does nothing
// while one is in flight or a field it needs is empty.
//
// A call in flight leaves the status line as it reads, since the call took the secrets from their
// fields. An edit of a kind whose credentials belong to its user, given no secret, saves the
// address alone. The secrets leave their fields for the call, and the fields are wiped.
//
// Returns:
//   - tea.Cmd: the call, which delivers an [ask.ServerAddedMsg], an [ask.SourceEditedMsg], or an
//     [Ended].
func (d *Dialog) submit() tea.Cmd {
	if d.busy {
		return nil
	}

	if d.mode == modeEdit && d.kind.Decl.UserSignsIn && !d.inputs.SecretGiven(d.shown().Fields) {
		return d.save()
	}

	in, ok := d.filled()
	if !ok {
		return nil
	}

	d.Release()

	d.busy, d.gen = true, d.gen+1

	method := d.shown().Name

	switch d.mode {
	case modeEdit:
		// A kind whose credentials belong to its user signs in again with the secret given.
		d.status = form.Status{Text: status.SavingCopy, Tone: form.ToneBusy}
		if d.kind.Decl.UserSignsIn {
			d.status.Text = status.ConnectingCopy
		}

		return d.account().Edit(d.gen, strings.TrimSpace(d.name.Text()), method, in)
	case modeSignIn:
		d.status = form.Status{Text: status.ConnectingCopy, Tone: form.ToneBusy}

		return d.account().SignInAgain(d.gen, method, in)
	default:
		d.status = form.Status{Text: cmp.Or(d.kind.Busy, status.ConnectingCopy), Tone: form.ToneBusy}

		return d.account().Add(d.gen, method, in)
	}
}

// rename starts saving the new name of the edit that renames, unless a save is in flight or the
// name is empty. A name that did not change closes the dialog at once.
//
// Returns:
//   - tea.Cmd: the rename, which delivers an [ask.SourceRenamedMsg], or nil.
//   - bool: whether the dialog closed.
func (d *Dialog) rename() (tea.Cmd, bool) {
	name := strings.TrimSpace(d.name.Text())

	switch {
	case d.busy:
		return nil, false
	case name == "":
		d.status = form.Status{Text: status.MissingCopy + status.NameWhatCopy, Tone: form.ToneFailed}

		return nil, false
	case name == d.was:
		return nil, true
	default:
	}

	d.busy, d.gen = true, d.gen+1
	d.status = form.Status{Text: status.SavingCopy, Tone: form.ToneBusy}

	return d.account().Rename(d.gen, name, d.kind.Decl.Label), false
}

// save saves an edit's name and addresses and keeps the stored credentials.
//
// The wait for a code stops first. It saves nothing while a call is in flight, or when an address
// or the name is empty. Nor does it save when the user changed without a new sign-in.
//
// Returns:
//   - tea.Cmd: the edit, which delivers an [ask.SourceEditedMsg], or nil.
func (d *Dialog) save() tea.Cmd {
	in := &signin.Inputs{Text: map[string]string{}, Secrets: nil, SignInAgain: false}

	for _, field := range d.shown().Fields {
		if !field.Address {
			continue
		}

		input := d.inputs.Input(field.Name)
		if input.Empty() {
			d.status = form.Status{Text: status.MissingCopy + field.What, Tone: form.ToneFailed}

			return nil
		}

		in.Text[field.Name] = input.Text()
	}

	if user := d.inputs.Input(signin.FieldUser); user != nil && user.Text() != d.stored {
		d.status = form.Status{Text: status.NewUserSignsInCopy, Tone: form.ToneFailed}

		return nil
	}

	name, named := d.editName()
	if d.busy || !named || d.mode != modeEdit {
		return nil
	}

	d.pending.Stop()

	d.busy, d.gen = true, d.gen+1
	d.status = form.Status{Text: status.SavingCopy, Tone: form.ToneBusy}

	return d.account().Edit(d.gen, name, d.shown().Name, in)
}

// test starts testing the login the dialog would make, unless a field it needs is empty or a call
// is in flight. In an edit, empty secrets test the stored ones.
//
// Returns:
//   - tea.Cmd: the test, which delivers a [call.TestedMsg], or nil.
func (d *Dialog) test() tea.Cmd {
	in, ok := d.filled()
	if !ok || d.busy {
		return nil
	}

	d.gen++

	d.status = form.Status{Text: status.ConnectingCopy, Tone: form.ToneBusy}

	return d.account().Test(d.gen, d.shown().Name, in)
}

// filled returns what the shown method's fields hold as the sign-in takes them.
//
// Or it puts in the status line the first field left empty that the dialog needs. An add or a
// sign-in needs every field the kind does not declare optional. An edit needs the name, the fields
// the kind declares an edit requires, and the kept fields of a method the source does not sign in
// with.
//
// Returns:
//   - *signin.Inputs: the fields, by their sign-in names.
//   - bool: whether every field the dialog needs is filled.
func (d *Dialog) filled() (*signin.Inputs, bool) {
	edit := d.mode == modeEdit

	if edit && strings.TrimSpace(d.name.Text()) == "" {
		d.status = form.Status{Text: status.MissingCopy + status.NameWhatCopy, Tone: form.ToneFailed}

		return nil, false
	}

	in, missing := d.inputs.Filled(d.shown().Fields, func(field *kind.Field) bool {
		rule := d.rule(field.Name)

		return !rule.Optional && (!edit || rule.EditRequired || (rule.Kept && !d.keepsStored()))
	})
	if in == nil {
		d.status = form.Status{Text: status.MissingCopy + missing, Tone: form.ToneFailed}

		return nil, false
	}

	return in, true
}

// editName returns the name an edit saves, or puts in the status line that it is empty.
//
// Returns:
//   - string: the name, without its surrounding space, or "" outside an edit.
//   - bool: whether the dialog may go on, which it may outside an edit or with a name.
func (d *Dialog) editName() (string, bool) {
	if d.mode != modeEdit {
		return "", true
	}

	name := strings.TrimSpace(d.name.Text())
	if name == "" {
		d.status = form.Status{Text: status.MissingCopy + status.NameWhatCopy, Tone: form.ToneFailed}

		return "", false
	}

	return name, true
}

// ends takes in the end of the dialog's add, sign-in, save, or rename, or of its target's call.
//
// Parameters:
//   - msg: the message.
//
// Returns:
//   - cmd: the ask for the secrets store, the ask the target makes of a success, or nil.
//   - closed: whether the dialog closes, because the call succeeded.
//   - ok: whether the message ends one of the dialog's calls.
//
//nolint:nonamedreturns // Same-type returns need names.
func (d *Dialog) ends(msg tea.Msg) (cmd tea.Cmd, closed, ok bool) {
	switch msg := msg.(type) {
	case ask.ServerAddedMsg, ask.SourceEditedMsg, ask.SourceRenamedMsg:
		return d.landed(msg)
	case Ended:
		return d.ended(msg)
	default:
		return nil, false, false
	}
}

// landed takes in the end of an add or a sign-in outside an edit, or of a save or a rename in an
// edit.
//
// A success closes the dialog. A wait the dialog stopped itself changes nothing. A closed secrets
// store hands over to the flow that opens it. Any other failure says why, stops the sign-in, and
// returns a new source that waits for the browser, or the kind's own form, to its form.
//
// Parameters:
//   - msg: the end, an [ask.ServerAddedMsg], an [ask.SourceEditedMsg], or an
//     [ask.SourceRenamedMsg].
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
		d.failed(d.kind.Failures.Word(err))

		return nil, false, true
	}
}

// ended takes in the end of a call the dialog's target made.
//
// A success makes the target's ask and closes the dialog, or shows the account it linked with Done
// when the kind says so. A wait the dialog stopped itself changes nothing. Any other failure says
// why, in the kind's words or in those of the wait for the user on a page, and stops the call.
//
// Parameters:
//   - msg: the end.
//
// Returns:
//   - cmd: the ask the target makes of a success, or nil.
//   - closed: whether the dialog closes, because the call succeeded and names no account.
//   - ok: always true, since the end is the dialog's.
//
//nolint:nonamedreturns // Same-type returns need names.
func (d *Dialog) ended(msg Ended) (cmd tea.Cmd, closed, ok bool) {
	account, err := msg.End()

	d.busy = false

	switch {
	case err == nil && d.kind.LinkedAs != "":
		d.showLinked(account)

		return d.told(), false, true
	case err == nil:
		return d.told(), true, true
	case errors.Is(err, context.Canceled):
		return nil, false, true
	case d.shown().Page != nil:
		d.failed(d.shown().Page.Failures.Word(err))

		return nil, false, true
	default:
		d.failed(d.kind.Failures.Word(err))

		return nil, false, true
	}
}

// showLinked names the account a link linked, with Done in focus, in place of the wait. The wait
// stops, and the sign-in is dropped.
//
// Parameters:
//   - account: the account linked.
func (d *Dialog) showLinked(account string) {
	d.closeFlow()
	d.pending.Stop()
	d.paste.Hide()

	d.linked = true
	d.status = form.Status{Text: d.kind.LinkedAs + account, Tone: form.ToneDone}
	d.focus = form.Focus{At: 0, Count: d.controls()}
}

// told returns the ask the dialog's target makes of a call that succeeded.
//
// Returns:
//   - tea.Cmd: the ask, or nil for a target that makes none.
func (d *Dialog) told() tea.Cmd {
	if d.deps.Target == nil || d.deps.Target.Done == nil {
		return nil
	}

	done := d.deps.Target.Done

	return func() tea.Msg { return done }
}

// endOf returns whether a message ends an add, a sign-in, a save, or a rename, whether that call
// was an edit's, and the call's failure.
//
// Parameters:
//   - msg: the message.
//
// Returns:
//   - edit: whether the call was an edit's, a save or a rename.
//   - known: whether the message ends such a call.
//   - err: the call's failure, or nil.
//
//nolint:nonamedreturns // Same-type returns need names.
func endOf(msg tea.Msg) (edit, known bool, err error) {
	switch msg := msg.(type) {
	case ask.ServerAddedMsg:
		return false, true, msg.Err
	case ask.SourceEditedMsg:
		return true, true, msg.Err
	case ask.SourceRenamedMsg:
		return true, true, msg.Err
	default:
		return false, false, nil
	}
}
