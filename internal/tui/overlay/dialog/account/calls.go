// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package account

import (
	"context"
	"strings"

	tea "charm.land/bubbletea/v2"

	"github.com/nicholas-fedor/gofi/internal/signin"
	"github.com/nicholas-fedor/gofi/internal/tui/components/form"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/ask"
	"github.com/nicholas-fedor/gofi/internal/tui/overlay/dialog"
	"github.com/nicholas-fedor/gofi/internal/tui/overlay/dialog/account/kind"
	"github.com/nicholas-fedor/gofi/internal/tui/overlay/dialog/status"
)

// testedMsg delivers the outcome of testing a login.
type testedMsg struct {
	// err is the failure, or nil.
	err error
	// owner is the dialog that asked, which alone takes the outcome.
	owner any
	// found is what the login found.
	found signin.Result
	// gen is the call's number.
	gen uint64
}

// startedMsg delivers the outcome of starting a sign-in that waits on a code or for the browser.
type startedMsg struct {
	// err is the failure, or nil.
	err error
	// flow is the sign-in, waiting for approval, or nil.
	flow signin.Flow
	// owner is the dialog that asked, which alone takes the outcome.
	owner any
	// name is the name the new source takes, or "" for one named after its sign-in, or a source
	// signed in to again.
	name string
	// prompt is the sign-in's first step: the code the user approves and how long it stays
	// valid, or the page the browser opens and the paste that approves it too.
	prompt signin.Prompt
	// gen is the call's number.
	gen uint64
}

// The outcomes name the dialog that asked.
var (
	_ dialog.Outcome = (*testedMsg)(nil)
	_ dialog.Outcome = (*startedMsg)(nil)
)

// Call returns the dialog that asked for a test of a login, and the call's number.
//
// Returns:
//   - any: the dialog.
//   - uint64: the call's number.
func (m testedMsg) Call() (any, uint64) {
	return m.owner, m.gen
}

// Call returns the dialog that asked for a start of a sign-in that waits on a code, and the
// call's number.
//
// Returns:
//   - any: the dialog.
//   - uint64: the call's number.
func (m startedMsg) Call() (any, uint64) {
	return m.owner, m.gen
}

// submit starts the dialog's action: an add, a sign-in again or a save, unless one is in flight
// or a field it needs is empty. An edit of a kind whose credentials belong to its user, given no
// secret, saves the address alone. The secrets leave their fields for the call, and the fields
// are wiped.
//
// Returns:
//   - tea.Cmd: the call, which delivers an [ask.ServerAddedMsg] or an [ask.SourceEditedMsg],
//     or nil.
func (d *Dialog) submit() tea.Cmd {
	if d.mode == modeEdit && d.kind.Decl.UserSignsIn && !d.inputs.SecretGiven(d.shown().Fields) {
		return d.save()
	}

	in, ok := d.filled()
	if !ok || d.busy {
		return nil
	}

	d.Release()

	d.busy, d.gen = true, d.gen+1

	accts, gen, key, method := d.deps.Accounts, d.gen, d.key, d.shown().Name

	switch d.mode {
	case modeEdit:
		// A kind whose credentials belong to its user signs in again with the secret given.
		d.status = form.Status{Text: status.SavingCopy, Tone: form.ToneBusy}
		if d.kind.Decl.UserSignsIn {
			d.status.Text = status.ConnectingCopy
		}

		return d.runEdit(strings.TrimSpace(d.name.Text()), method, in)
	case modeSignIn:
		d.status = form.Status{Text: status.ConnectingCopy, Tone: form.ToneBusy}

		return d.deps.Run(func(ctx context.Context) tea.Msg {
			conn, err := signInAgain(ctx, accts, key, method, in)

			return ask.ServerAddedMsg{
				Err: err, Conn: conn, Owner: d, Albums: ask.NoCount, Gen: gen, Relinked: true,
			}
		})
	default:
		d.status = form.Status{Text: status.ConnectingCopy, Tone: form.ToneBusy}

		return d.runAdd(method, in)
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

	accts, gen, key, label := d.deps.Accounts, d.gen, d.key, d.kind.Decl.Label

	return d.deps.Run(func(ctx context.Context) tea.Msg {
		acct, err := accts.Rename(ctx, key, name)
		if err != nil {
			return ask.SourceRenamedMsg{Err: err, Owner: d, Key: key, Name: "", Gen: gen}
		}

		return ask.SourceRenamedMsg{Err: nil, Owner: d, Key: key, Name: acct.DisplayName(label), Gen: gen}
	}), false
}

// save saves an edit's name and addresses, keeping the stored credentials.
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

	return d.runEdit(name, d.shown().Name, in)
}

// test starts testing the login the dialog would make, unless a field it needs is empty or a
// call is in flight. In an edit, empty secrets test the stored ones.
//
// Returns:
//   - tea.Cmd: the test, which delivers a testedMsg, or nil.
func (d *Dialog) test() tea.Cmd {
	in, ok := d.filled()
	if !ok || d.busy {
		return nil
	}

	d.gen++

	d.status = form.Status{Text: status.ConnectingCopy, Tone: form.ToneBusy}

	accts, gen, key, kindName, method, edit := d.deps.Accounts, d.gen, d.key, d.kind.Name, d.shown().Name,
		d.mode == modeEdit

	return d.deps.Run(func(ctx context.Context) tea.Msg {
		var (
			found signin.Result
			err   error
		)

		if edit {
			found, err = accts.TestEdit(ctx, key, method, in)
		} else {
			found, err = accts.Test(ctx, kindName, method, in)
		}

		return testedMsg{err: err, owner: d, found: found, gen: gen}
	})
}

// runEdit runs the edit of the source the dialog edits under the call's number, which gives the
// source name and signs in again when in gives a secret.
//
// Parameters:
//   - name: the source's new name.
//   - method: the sign-in method.
//   - in: what the edit gives.
//
// Returns:
//   - tea.Cmd: the edit, which delivers an [ask.SourceEditedMsg].
func (d *Dialog) runEdit(name, method string, in *signin.Inputs) tea.Cmd {
	accts, gen, key := d.deps.Accounts, d.gen, d.key

	return d.deps.Run(func(ctx context.Context) tea.Msg {
		conn, err := accts.Edit(ctx, key, name, method, in)

		return ask.SourceEditedMsg{Err: err, Owner: d, Conn: conn, Gen: gen}
	})
}

// runAdd runs the sign-in to a new source of the dialog's kind under the call's number, and its
// add.
//
// Parameters:
//   - method: the sign-in method.
//   - in: what the sign-in takes.
//
// Returns:
//   - tea.Cmd: the add, which delivers an [ask.ServerAddedMsg].
func (d *Dialog) runAdd(method string, in *signin.Inputs) tea.Cmd {
	accts, gen, kindName := d.deps.Accounts, d.gen, d.kind.Name

	return d.deps.Run(func(ctx context.Context) tea.Msg {
		conn, found, err := add(ctx, accts, kindName, method, in)

		return ask.ServerAddedMsg{
			Err: err, Conn: conn, Owner: d, Albums: found.Albums, Gen: gen, Relinked: false,
		}
	})
}

// filled returns what the shown method's fields hold as the sign-in takes them. Or it puts in the
// status line the first field left empty that the dialog needs. An add or a sign-in needs every
// field. An edit needs the name, the fields the kind declares an edit requires, and the kept
// fields of a method the source does not sign in with.
//
// Returns:
//   - *signin.Inputs: the fields, by their sign-in names.
//   - bool: whether every field the dialog needs holds something.
func (d *Dialog) filled() (*signin.Inputs, bool) {
	edit := d.mode == modeEdit

	if edit && strings.TrimSpace(d.name.Text()) == "" {
		d.status = form.Status{Text: status.MissingCopy + status.NameWhatCopy, Tone: form.ToneFailed}

		return nil, false
	}

	in, missing := d.inputs.Filled(d.shown().Fields, func(field *kind.Field) bool {
		rule := d.rule(field.Name)

		return !edit || rule.EditRequired || (rule.Kept && !d.keepsStored())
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
//   - bool: whether the dialog may go on: outside an edit, or with a name.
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

// endOf returns whether a message ends an add, a sign-in, a save or a rename, whether that call
// was an edit's, and the failure it carries.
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
