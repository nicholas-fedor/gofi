// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package tui

import (
	"context"
	"strings"

	tea "charm.land/bubbletea/v2"

	"github.com/nicholas-fedor/gofi/internal/sources/accounts"
	"github.com/nicholas-fedor/gofi/internal/sources/subsonic"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/keymap"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/widget/dialog"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/widget/form"
)

// subsonicEditDialog is the Edit dialog of a Subsonic server: the Add Navidrome / Subsonic dialog
// with the server's name first, its address and user filled in, and a password that keeps the
// stored credentials while it is empty. The password stays in its field only until a call takes
// it.
//
// A subsonicEditDialog holds no lock, so only the update loop may use it. Its calls run outside
// the loop and hand their outcome back as messages for land.
type subsonicEditDialog struct {
	// editor tests and saves the edit.
	editor SourceEditor
	// run turns work into a command that runs outside the update loop.
	run runFunc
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

// sourceEditedMsg delivers the outcome of saving a server's edit. A saved edit changes the
// sources whether its dialog still shows or not.
type sourceEditedMsg struct {
	// err is the failure, or nil when the edit was saved.
	err error
	// owner is the dialog that asked, which alone takes the outcome.
	owner any
	// conn is the server's new connection.
	conn accounts.Connection
	// gen is the call's number in its dialog.
	gen uint64
}

// Controls of the Edit dialog of a Subsonic server, in focus order.
const (
	// subsonicEditNameControl is the Name field.
	subsonicEditNameControl = iota
	// subsonicEditURLControl is the Server URL field.
	subsonicEditURLControl
	// subsonicEditUserControl is the Username field.
	subsonicEditUserControl
	// subsonicEditPasswordControl is the Password field.
	subsonicEditPasswordControl
	// subsonicEditTestControl is the Test button.
	subsonicEditTestControl
	// subsonicEditCancelControl is the Cancel button.
	subsonicEditCancelControl
	// subsonicEditSaveControl is the Save button.
	subsonicEditSaveControl
	// subsonicEditControls is how many controls take focus.
	subsonicEditControls
)

// Copy of the edit dialogs, from the edit flow boards.
const (
	// editTitleCopy starts the title of an edit dialog, before the source's name.
	editTitleCopy = "Edit "
	// subsonicEditFields is how many fields the Edit dialog of a Subsonic server asks for.
	subsonicEditFields = 4
)

// The edit outcomes name their dialog.
var (
	_ outcome       = sourceEditedMsg{}
	_ dialog.Dialog = (*subsonicEditDialog)(nil)
)

// newSubsonicEdit returns the Edit dialog of a Subsonic server: its name, address and user
// filled in, the password empty, and the focus on the name.
//
// Parameters:
//   - editor: tests and saves the edit.
//   - run: turns work into a command that runs outside the update loop.
//   - src: the server, by key and name.
//   - details: the server's address and user.
//
// Returns:
//   - *subsonicEditDialog: the dialog.
func newSubsonicEdit(editor SourceEditor, run runFunc, src *Source, details serverDetails) *subsonicEditDialog {
	return &subsonicEditDialog{
		editor: editor, run: run, source: src.Key, title: editTitleCopy + src.Name,
		status: form.Status{Text: "", Tone: form.ToneNone}, name: form.NewInput(src.Name),
		url:  form.NewInput(details.url),
		user: form.NewInput(details.user), password: form.NewMaskedInput(),
		focus: form.Focus{At: subsonicEditNameControl, Count: subsonicEditControls}, gen: 0, saving: false,
	}
}

// call returns the dialog that asked and the call's number in it.
//
// Returns:
//   - any: the dialog.
//   - uint64: the call's number.
func (m sourceEditedMsg) call() (any, uint64) {
	return m.owner, m.gen
}

// Key handles a key press as the Add Navidrome / Subsonic dialog does: tab, shift+tab and the up
// and down arrows move the focus, enter presses the button in focus or moves on from a field, the
// Password field's enter saves, and esc closes the dialog, as Cancel does. Every other key edits
// the field in focus.
//
// Parameters:
//   - key: the key press.
//   - text: the text the key types, or "".
//
// Returns:
//   - tea.Cmd: the test or the save, or nil.
//   - bool: whether the dialog closed.
func (d *subsonicEditDialog) Key(key, text string) (tea.Cmd, bool) {
	switch {
	case key == keymap.Esc:
		return nil, true
	case key == keymap.Enter:
		return d.press()
	case d.focus.Move(key):
		return nil, false
	default:
		field := d.field()
		if field != nil && !field.CursorKey(key) && field.Edit(key, text) {
			d.status = form.Status{Text: "", Tone: form.ToneNone}
		}

		return nil, false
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
func (d *subsonicEditDialog) Land(msg tea.Msg) (cmd tea.Cmd, closed, ok bool) {
	current, mine := claim(d, d.gen, msg)
	if !current {
		return nil, false, mine
	}

	switch msg := msg.(type) {
	case subsonicTestedMsg:
		d.status = loginStatus(msg.err, &msg.login)

		return nil, false, true
	case sourceEditedMsg:
		d.saving = false

		if msg.err == nil {
			return nil, true, true
		}

		d.status = failedStatus(msg.err)

		return nil, false, true
	default:
		return nil, false, false
	}
}

// Paste puts pasted text into the field in focus.
//
// Parameters:
//   - text: the text.
//
// Returns:
//   - tea.Cmd: nil.
func (d *subsonicEditDialog) Paste(text string) tea.Cmd {
	field := d.field()
	if field != nil {
		field.Insert(text)

		d.status = form.Status{Text: "", Tone: form.ToneNone}
	}

	return nil
}

// Release wipes the password, as the dialog closes.
func (d *subsonicEditDialog) Release() {
	d.password.Wipe()
}

// edit returns what the fields hold, or puts in the status line the first one left empty that
// the edit needs: the name and the address.
//
// Returns:
//   - string: the name.
//   - subsonic.Edit: the address, the user and the password.
//   - bool: whether the name and the address hold something.
func (d *subsonicEditDialog) edit() (string, subsonic.Edit, bool) {
	name := strings.TrimSpace(d.name.Text())

	switch {
	case name == "":
		d.status = form.Status{Text: missingCopy + nameWhatCopy, Tone: form.ToneFailed}
	case d.url.Empty():
		d.status = form.Status{Text: missingCopy + "server URL", Tone: form.ToneFailed}
	default:
		return name, subsonic.Edit{Password: d.password.Secret(), URL: d.url.Text(), User: d.user.Text()}, true
	}

	return "", subsonic.Edit{}, false
}

// field returns the field in focus.
//
// Returns:
//   - *form.Input: the field, or nil while a button has focus.
func (d *subsonicEditDialog) field() *form.Input {
	switch d.focus.At {
	case subsonicEditNameControl:
		return &d.name
	case subsonicEditURLControl:
		return &d.url
	case subsonicEditUserControl:
		return &d.user
	case subsonicEditPasswordControl:
		return &d.password
	default:
		return nil
	}
}

// press presses the control in focus: enter in a field moves to the next control, but the
// Password field's saves, as Save does. Test tests the login, and Cancel closes the dialog.
//
// Returns:
//   - tea.Cmd: the test or the save, or nil.
//   - bool: whether the dialog closed.
func (d *subsonicEditDialog) press() (tea.Cmd, bool) {
	switch d.focus.At {
	case subsonicEditNameControl, subsonicEditURLControl, subsonicEditUserControl:
		d.focus.Next()
	case subsonicEditPasswordControl, subsonicEditSaveControl:
		return d.save(), false
	case subsonicEditTestControl:
		return d.test(), false
	case subsonicEditCancelControl:
		return nil, true
	default:
		// Every control is listed above.
	}

	return nil, false
}

// save starts saving the edit, unless a save is in flight or the name or the address is empty.
// The password leaves its field for the call, and the field is wiped.
//
// Returns:
//   - tea.Cmd: the save, which delivers a sourceEditedMsg, or nil.
func (d *subsonicEditDialog) save() tea.Cmd {
	name, edit, ok := d.edit()
	if !ok || d.saving {
		return nil
	}

	d.password.Wipe()

	d.saving, d.gen = true, d.gen+1
	d.status = form.Status{Text: savingCopy, Tone: form.ToneBusy}

	editor, gen, key := d.editor, d.gen, d.source

	return d.run(func(ctx context.Context) tea.Msg {
		conn, err := editor.EditSubsonic(ctx, key, name, &edit)

		return sourceEditedMsg{err: err, owner: d, conn: conn, gen: gen}
	})
}

// test starts testing the login the edit would save, unless the address is empty or a save is in
// flight. An empty password tests the stored credentials.
//
// Returns:
//   - tea.Cmd: the test, which delivers a subsonicTestedMsg, or nil.
func (d *subsonicEditDialog) test() tea.Cmd {
	_, edit, ok := d.edit()
	if !ok || d.saving {
		return nil
	}

	d.gen++

	d.status = form.Status{Text: connectingCopy, Tone: form.ToneBusy}

	editor, gen, key := d.editor, d.gen, d.source

	return d.run(func(ctx context.Context) tea.Msg {
		login, err := editor.TestSubsonicEdit(ctx, key, &edit)

		return subsonicTestedMsg{err: err, owner: d, login: login, gen: gen}
	})
}
