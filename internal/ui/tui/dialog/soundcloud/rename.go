// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package soundcloud

import (
	"context"
	"strings"

	tea "charm.land/bubbletea/v2"

	signindialog "github.com/nicholas-fedor/gofi/internal/ui/tui/dialog/signin"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/dialog/status"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/widget/dialog"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/widget/form"
)

// RenameDialog is the Edit dialog of a SoundCloud source: its name alone, since
// SoundCloud keeps the rest and Sign in on its card signs in to it again.
//
// A RenameDialog holds no lock, so only the update loop may use it. Its calls run
// outside the loop and hand their outcome back as messages for Land.
type RenameDialog struct {
	// accounts saves the new name.
	accounts Accounts
	// run turns work into a command that runs outside the update loop.
	run func(fn func(ctx context.Context) tea.Msg) tea.Cmd
	// source is the source as the dialog opened.
	source signindialog.Source
	// title is the dialog's title, Edit and the source's name.
	title string
	// status is the status line.
	status form.Status
	// name is the source's name.
	name form.Input
	// focus is the control in focus.
	focus form.Focus
	// gen numbers the calls, so the outcome of one the dialog no longer waits for is dropped.
	gen uint64
	// saving reports whether a save is in flight.
	saving bool
}

// Controls of the Edit dialog of a SoundCloud source, in focus order.
const (
	// renameNameControl is the Name field.
	renameNameControl = iota
	// renameCancelControl is the Cancel button.
	renameCancelControl
	// renameSaveControl is the Save button.
	renameSaveControl
	// renameControls is how many controls take focus.
	renameControls
)

// renameFields is how many fields the Edit dialog of a SoundCloud source asks for.
const renameFields = 1

// NewRename returns the Edit dialog of a SoundCloud source, with its name filled in and in
// focus.
//
// Parameters:
//   - deps: the accounts that save the new name, and how their calls run.
//   - src: the source.
//
// Returns:
//   - *RenameDialog: the dialog.
func NewRename(deps Deps, src *signindialog.Source) *RenameDialog {
	return &RenameDialog{
		accounts: deps.Accounts, run: deps.Run, source: *src, title: signindialog.EditTitleCopy + src.Name,
		status: form.Status{Text: "", Tone: form.ToneNone}, name: form.NewInput(src.Name),
		focus: form.Focus{At: renameNameControl, Count: renameControls}, gen: 0, saving: false,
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
func (d *RenameDialog) Land(msg tea.Msg) (cmd tea.Cmd, closed, ok bool) {
	current, mine := dialog.Claim(d, d.gen, msg)
	if !current {
		return nil, false, mine
	}

	renamed, isRename := msg.(RenamedMsg)
	if !isRename {
		return nil, false, false
	}

	d.saving = false

	if renamed.Err == nil {
		return nil, true, true
	}

	d.status = status.Failed(renamed.Err)

	return nil, false, true
}

// Release drops nothing, since the dialog holds no secret.
func (*RenameDialog) Release() {}

// save starts saving the new name, unless a save is in flight or the name is empty. A name that
// did not change closes the dialog at once.
//
// Returns:
//   - tea.Cmd: the save, which delivers a [RenamedMsg], or nil.
//   - bool: whether the dialog closed.
func (d *RenameDialog) save() (tea.Cmd, bool) {
	name := strings.TrimSpace(d.name.Text())

	switch {
	case d.saving:
		return nil, false
	case name == "":
		d.status = form.Status{Text: status.MissingCopy + status.NameWhatCopy, Tone: form.ToneFailed}

		return nil, false
	case name == d.source.Name:
		return nil, true
	default:
	}

	d.saving, d.gen = true, d.gen+1
	d.status = form.Status{Text: status.SavingCopy, Tone: form.ToneBusy}

	accts, gen, key := d.accounts, d.gen, d.source.Key

	return d.run(func(ctx context.Context) tea.Msg {
		acct, err := accts.Rename(ctx, key, name)

		return RenamedMsg{Err: err, Owner: d, Account: acct, Key: key, Gen: gen}
	}), false
}
