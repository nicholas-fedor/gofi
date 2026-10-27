// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package jellyfin

import (
	"context"
	"strings"

	tea "charm.land/bubbletea/v2"

	"github.com/nicholas-fedor/gofi/internal/source/jellyfin"
	signindialog "github.com/nicholas-fedor/gofi/internal/ui/tui/dialog/signin"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/dialog/status"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/widget/dialog"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/widget/form"
)

// NewEdit returns the Edit dialog of a Jellyfin server: Add Jellyfin with the server's name
// first, its address and user filled in, Save after Cancel in both modes, and the focus on the
// name. Save keeps the token unless the user signs in again, with Quick Connect or a password.
//
// Parameters:
//   - deps: the editor that saves the edit, and how its calls run.
//   - src: the server, by key and name, with its address and user.
//
// Returns:
//   - *Dialog: the dialog, titled Edit and the server's name.
func NewEdit(deps Deps, src *signindialog.Source) *Dialog {
	edit := New(deps)

	edit.editing = src.Key
	edit.title, edit.action = signindialog.EditTitleCopy+src.Name, dialog.SaveCopy
	edit.name, edit.url = form.NewInput(src.Name), form.NewInput(src.URL)
	edit.user, edit.signedIn = form.NewInput(src.User), src.User
	edit.focus = edit.ring(nameControl)

	return edit
}

// at returns the control in focus, counted as the Add Jellyfin dialog counts its controls, with
// an edit's Name before them.
//
// Returns:
//   - int: the control, nameControl for the Name of an edit.
func (d *Dialog) at() int {
	return d.focus.At - d.lead()
}

// editName returns the name an edit saves, or puts in the status line that it is empty.
//
// Returns:
//   - string: the name, without its surrounding space, or "" outside an edit.
//   - bool: whether the dialog may go on: outside an edit, or with a name.
func (d *Dialog) editName() (string, bool) {
	if d.editing == "" {
		return "", true
	}

	name := strings.TrimSpace(d.name.Text())
	if name == "" {
		d.status = form.Status{Text: status.MissingCopy + status.NameWhatCopy, Tone: form.ToneFailed}

		return "", false
	}

	return name, true
}

// lead returns how many controls come before the address: the Name of an edit, or none.
//
// Returns:
//   - int: 1 for an edit, or 0.
func (d *Dialog) lead() int {
	if d.editing != "" {
		return 1
	}

	return 0
}

// ring returns the focus of the dialog's mode on a control: the controls of the Quick Connect or
// password mode, with an edit's Name before them and its Save after the Quick Connect mode's
// Cancel.
//
// Parameters:
//   - control: the control in focus, as the Add Jellyfin dialog counts it.
//
// Returns:
//   - form.Focus: the focus.
func (d *Dialog) ring(control int) form.Focus {
	count := quickControls

	switch {
	case d.withPassword:
		count = passwordControls
	case d.editing != "":
		count++
	default:
		// The Add Jellyfin dialog's Quick Connect mode has no Save.
	}

	return form.Focus{At: control + d.lead(), Count: count + d.lead()}
}

// save saves an edit's name and address, keeping the token, unless the name or the address is
// empty, the user changed without a new sign-in, or a call is in flight. The wait for a code
// stops first.
//
// Returns:
//   - tea.Cmd: the edit, which delivers a [signindialog.SourceEditedMsg], or nil.
func (d *Dialog) save() tea.Cmd {
	if d.url.Empty() {
		d.status = form.Status{Text: status.MissingCopy + "server URL", Tone: form.ToneFailed}

		return nil
	}

	if d.user.Text() != d.signedIn {
		d.status = form.Status{Text: status.NewUserSignsInCopy, Tone: form.ToneFailed}

		return nil
	}

	name, named := d.editName()
	if d.busy || !named || d.editing == "" {
		return nil
	}

	d.stopWait()

	d.busy, d.gen = true, d.gen+1
	d.status = form.Status{Text: status.SavingCopy, Tone: form.ToneBusy}

	accts, gen, key, in := d.deps.Accounts, d.gen, d.editing, urlInputs(d.url.Text())

	return d.deps.Run(func(ctx context.Context) tea.Msg {
		conn, err := accts.Edit(ctx, key, name, jellyfin.MethodPassword, in)

		return signindialog.SourceEditedMsg{Err: err, Owner: d, Conn: conn, Gen: gen}
	})
}

// zone returns the zone of a control, at its place in the focus order.
//
// Parameters:
//   - control: the control, as the Add Jellyfin dialog counts it.
//
// Returns:
//   - dialog.ControlZone: the zone.
func (d *Dialog) zone(control int) dialog.ControlZone {
	return dialog.ControlZone{Index: control + d.lead()}
}
