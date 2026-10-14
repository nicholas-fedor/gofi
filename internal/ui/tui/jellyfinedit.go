// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package tui

import (
	"context"
	"strings"

	tea "charm.land/bubbletea/v2"
)

// jellyfinEditDeps is what [newJellyfinEdit] builds the Edit dialog of a Jellyfin server from.
type jellyfinEditDeps struct {
	// parent is the context the wait for approval derives from.
	parent context.Context //nolint:containedctx // The dialog's waits derive from the model's lifetime.
	// editor saves the edit.
	editor SourceEditor
	// run turns work into a command that runs outside the update loop.
	run runFunc
	// src is the server.
	src *Source
	// details is the server's address and user.
	details serverDetails
}

// newJellyfinEdit returns the Edit dialog of a Jellyfin server: the Add Jellyfin dialog with the
// server's name first, its address and user filled in, Save after Cancel in both modes, and the
// focus on the name. Save keeps the token unless the user signs in again, with Quick Connect or
// a password.
//
// Parameters:
//   - deps: the editor, how to run its calls, and the server.
//
// Returns:
//   - *jellyfinDialog: the dialog, titled Edit and the server's name.
func newJellyfinEdit(deps *jellyfinEditDeps) *jellyfinDialog {
	dialog := newJellyfinDialog(&jellyfinDeps{
		parent: deps.parent, adder: nil, run: deps.run, src: nil, details: serverDetails{url: "", user: ""},
	})

	dialog.editor, dialog.editing = deps.editor, deps.src.Key
	dialog.title, dialog.action = editTitleCopy+deps.src.Name, saveCopy
	dialog.name, dialog.url = newTextField(deps.src.Name), newTextField(deps.details.url)
	dialog.user, dialog.signedIn = newTextField(deps.details.user), deps.details.user
	dialog.focus = dialog.ring(jellyfinNameControl)

	return dialog
}

// at returns the control in focus, counted as the Add Jellyfin dialog counts its controls, with
// an edit's Name before them.
//
// Returns:
//   - int: the control, jellyfinNameControl for the Name of an edit.
func (d *jellyfinDialog) at() int {
	return d.focus.at - d.lead()
}

// editName returns the name an edit saves, or puts in the status line that it is empty.
//
// Returns:
//   - string: the name, without its surrounding space, or "" outside an edit.
//   - bool: whether the dialog may go on: outside an edit, or with a name.
func (d *jellyfinDialog) editName() (string, bool) {
	if d.editing == "" {
		return "", true
	}

	name := strings.TrimSpace(d.name.text())
	if name == "" {
		d.status = flowStatus{text: missingCopy + nameWhatCopy, tone: toneFailed}

		return "", false
	}

	return name, true
}

// lead returns how many controls come before the address: the Name of an edit, or none.
//
// Returns:
//   - int: 1 for an edit, or 0.
func (d *jellyfinDialog) lead() int {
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
//   - focusRing: the focus.
func (d *jellyfinDialog) ring(control int) focusRing {
	count := jellyfinQuickControls

	switch {
	case d.withPassword:
		count = jellyfinPasswordControls
	case d.editing != "":
		count++
	default:
		// The Add Jellyfin dialog's Quick Connect mode has no Save.
	}

	return focusRing{at: control + d.lead(), count: count + d.lead()}
}

// save saves an edit's name and address, keeping the token, unless the name or the address is
// empty, the user changed without a new sign-in, or a call is in flight. The wait for a code
// stops first.
//
// Returns:
//   - tea.Cmd: the edit, which delivers a sourceEditedMsg, or nil.
func (d *jellyfinDialog) save() tea.Cmd {
	if d.url.empty() {
		d.status = flowStatus{text: missingCopy + "server URL", tone: toneFailed}

		return nil
	}

	if d.user.text() != d.signedIn {
		d.status = flowStatus{text: newUserSignsInCopy, tone: toneFailed}

		return nil
	}

	name, named := d.editName()
	if d.busy || !named || d.editing == "" {
		return nil
	}

	d.stopWait()

	d.busy, d.gen = true, d.gen+1
	d.status = flowStatus{text: savingCopy, tone: toneBusy}

	editor, gen, key, rawURL := d.editor, d.gen, d.editing, d.url.text()

	return d.run(func(ctx context.Context) tea.Msg {
		conn, err := editor.EditJellyfin(ctx, key, name, rawURL)

		return sourceEditedMsg{err: err, owner: d, conn: conn, gen: gen}
	})
}

// zone returns the zone of a control, at its place in the focus order.
//
// Parameters:
//   - control: the control, as the Add Jellyfin dialog counts it.
//
// Returns:
//   - formZone: the zone.
func (d *jellyfinDialog) zone(control int) formZone {
	return formZone{index: control + d.lead()}
}
