// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package subsonic

import (
	tea "charm.land/bubbletea/v2"

	signindialog "github.com/nicholas-fedor/gofi/internal/ui/tui/dialog/signin"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/dialog/status"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/widget/dialog"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/widget/form"
)

// EditDialog is the Edit dialog of a Subsonic server: Add Navidrome / Subsonic with the server's
// name first, its address and user filled in, and a password that keeps the stored credentials
// while it is empty. The password stays in its field only until a call takes it.
//
// An EditDialog holds no lock, so only the update loop may use it. Its calls run outside the
// loop and hand their outcome back as messages for Land.
type EditDialog struct {
	// deps tests and saves the edit.
	deps Deps
	// source is the key of the server.
	source string
	// title is the dialog's title, Edit and the server's name.
	title string
	// status is the status line.
	status form.Status
	// name is the server's name.
	name form.Input
	// url is the server address.
	url form.Input
	// user is the account name.
	user form.Input
	// password is a new password, masked, or empty to keep the stored credentials.
	password form.Input
	// focus is the control in focus.
	focus form.Focus
	// gen numbers the calls, so the outcome of one the dialog no longer waits for is dropped.
	gen uint64
	// saving reports whether a save is in flight.
	saving bool
}

// Controls of the Edit dialog of a Subsonic server, in focus order.
const (
	// editNameControl is the Name field.
	editNameControl = iota
	// editURLControl is the Server URL field.
	editURLControl
	// editUserControl is the Username field.
	editUserControl
	// editPasswordControl is the Password field.
	editPasswordControl
	// editTestControl is the Test button.
	editTestControl
	// editCancelControl is the Cancel button.
	editCancelControl
	// editSaveControl is the Save button.
	editSaveControl
	// editControls is how many controls take focus.
	editControls
)

// editFields is how many fields the Edit dialog of a Subsonic server asks for.
const editFields = 4

// NewEdit returns the Edit dialog of a Subsonic server: its name, address and user filled in,
// the password empty, and the focus on the name.
//
// Parameters:
//   - deps: the editor that tests and saves the edit, and how its calls run.
//   - src: the server, by key and name, with its address and user.
//
// Returns:
//   - *EditDialog: the dialog.
func NewEdit(deps Deps, src *signindialog.Source) *EditDialog {
	return &EditDialog{
		deps: deps, source: src.Key, title: signindialog.EditTitleCopy + src.Name,
		status: form.Status{Text: "", Tone: form.ToneNone}, name: form.NewInput(src.Name),
		url: form.NewInput(src.URL), user: form.NewInput(src.User), password: form.NewMaskedInput(),
		focus: form.Focus{At: editNameControl, Count: editControls}, gen: 0, saving: false,
	}
}

// Land takes in the outcome of the dialog's test or save. An outcome the dialog no longer waits
// for is dropped.
//
// Parameters:
//   - msg: the message.
//
// Returns:
//   - tea.Cmd: nil, since the dialog starts nothing as a call ends.
//   - bool: whether the dialog closed, because its save succeeded.
//   - bool: whether the message was the dialog's.
//
//nolint:nonamedreturns // Same-type returns need names.
func (d *EditDialog) Land(msg tea.Msg) (cmd tea.Cmd, closed, ok bool) {
	current, mine := dialog.Claim(d, d.gen, msg)
	if !current {
		return nil, false, mine
	}

	switch msg := msg.(type) {
	case testedMsg:
		d.status = loginStatus(msg.err, &msg.found)

		return nil, false, true
	case signindialog.SourceEditedMsg:
		d.saving = false

		if msg.Err == nil {
			return nil, true, true
		}

		d.status = status.Failed(msg.Err)

		return nil, false, true
	default:
		return nil, false, false
	}
}

// Release wipes the password, as the dialog closes.
func (d *EditDialog) Release() {
	d.password.Wipe()
}
