// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package plex

import (
	tea "charm.land/bubbletea/v2"

	signindialog "github.com/nicholas-fedor/gofi/internal/ui/tui/dialog/signin"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/dialog/status"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/widget/dialog"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/widget/form"
)

// EditDialog is the Edit dialog of a Plex server: its name, and Link again, which hands over
// to the Link Plex dialog that signs in to the server again, since plex.tv keeps the rest.
//
// An EditDialog holds no lock, so only the update loop may use it. Its calls run outside the
// loop and hand their outcome back as messages for Land.
type EditDialog struct {
	// deps saves the new name.
	deps Deps
	// source is the key of the server.
	source string
	// title is the dialog's title, Edit and the server's name.
	title string
	// was is the server's name as the dialog opened.
	was string
	// status is the status line.
	status form.Status
	// name is the server's name.
	name form.Input
	// focus is the control in focus.
	focus form.Focus
	// gen numbers the calls, so the outcome of one the dialog no longer waits for is dropped.
	gen uint64
	// saving reports whether a save is in flight.
	saving bool
}

// Controls of the Edit dialog of a Plex server, in focus order.
const (
	// editNameControl is the Name field.
	editNameControl = iota
	// editLinkControl is the Link again button.
	editLinkControl
	// editCancelControl is the Cancel button.
	editCancelControl
	// editSaveControl is the Save button.
	editSaveControl
	// editControls is how many controls take focus.
	editControls
)

// Copy and layout of the Edit dialog of a Plex server.
const (
	// linkAgainCopy is the button that links the server again through plex.tv.
	linkAgainCopy = "Link again"
	// editFields is how many fields the dialog asks for.
	editFields = 1
)

// NewEdit returns the Edit dialog of a Plex server, with its name filled in and in focus.
//
// Parameters:
//   - deps: the editor that saves the new name, and how its calls run.
//   - src: the server, by key and name.
//
// Returns:
//   - *EditDialog: the dialog.
func NewEdit(deps Deps, src *signindialog.Source) *EditDialog {
	return &EditDialog{
		deps: deps, source: src.Key, title: signindialog.EditTitleCopy + src.Name, was: src.Name,
		status: form.Status{Text: "", Tone: form.ToneNone}, name: form.NewInput(src.Name),
		focus: form.Focus{At: editNameControl, Count: editControls}, gen: 0, saving: false,
	}
}

// Land takes in the outcome of the dialog's save. An outcome the dialog no longer waits for is
// dropped.
//
// Parameters:
//   - msg: the message.
//
// Returns:
//   - tea.Cmd: nil.
//   - bool: whether the dialog closed, because the save succeeded.
//   - bool: whether the message was the dialog's.
//
//nolint:nonamedreturns // Same-type returns need names.
func (d *EditDialog) Land(msg tea.Msg) (cmd tea.Cmd, closed, ok bool) {
	current, mine := dialog.Claim(d, d.gen, msg)
	if !current {
		return nil, false, mine
	}

	edited, isEdit := msg.(signindialog.SourceEditedMsg)
	if !isEdit {
		return nil, false, false
	}

	d.saving = false

	if edited.Err == nil {
		return nil, true, true
	}

	d.status = status.Failed(edited.Err)

	return nil, false, true
}

// Release drops nothing, since the dialog holds no secret.
func (*EditDialog) Release() {}
