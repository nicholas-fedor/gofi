// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package folder

import (
	"context"

	tea "charm.land/bubbletea/v2"

	"github.com/nicholas-fedor/gofi/internal/tui/components/box"
	"github.com/nicholas-fedor/gofi/internal/tui/components/form"
	"github.com/nicholas-fedor/gofi/internal/tui/overlay/dialog"
	"github.com/nicholas-fedor/gofi/internal/tui/overlay/dialog/status"
)

// Deps is what the Add folder dialog calls outside itself.
type Deps struct {
	// Check resolves the path the user gave as the music folders setting stores it. It fails
	// unless the path names a folder that is there, as [settings.ExpandFolder] does. It runs
	// outside the update loop.
	Check func(path string) (string, error)
	// Keep adds a folder that is there to the music folders.
	Keep func(root string) tea.Cmd
	// Run turns work into a command that runs outside the update loop.
	Run func(fn func(ctx context.Context) tea.Msg) tea.Cmd
}

// Dialog is the Add folder dialog of the Settings view's Library section: a path to add to the
// music folders, which must name a folder that is there.
//
// A Dialog holds no lock, so only the update loop may use it. Its check runs outside the loop
// and hands its outcome back as a message for Land.
type Dialog struct {
	// deps checks the path and keeps the folder.
	deps Deps
	// status is the status line.
	status form.Status
	// folder is the path.
	folder form.Input
	// focus is the control in focus.
	focus form.Focus
	// gen numbers the checks, so the outcome of one the dialog no longer waits for is dropped.
	gen uint64
}

// Controls of the Add folder dialog in focus order. [Dialog.Click] and the dialog's
// [dialog.ControlZone] tags count in this order.
const (
	// FieldControl is the Folder field.
	FieldControl = iota
	// CancelControl is the Cancel button.
	CancelControl
	// AddControl is the Add button.
	AddControl
	// Controls is how many controls take focus.
	Controls
)

// Copy of the Add folder dialog, in the voice of the flow dialogs.
const (
	// title is the dialog's title.
	title = "Add folder"
	// labelCopy labels the path.
	labelCopy = "Folder"
	// whatCopy names the path in the status line of a field left empty.
	whatCopy = "folder"
	// addCopy is the button that adds the folder.
	addCopy = "Add"
)

// The Add folder dialog is an open dialog that names its blank rows.
var (
	_ dialog.Dialog = (*Dialog)(nil)
	_ box.GapLister = (*Dialog)(nil)
)

// New returns the dialog with an empty path in focus.
//
// Parameters:
//   - deps: what checks the path and keeps the folder, and how the check runs.
//
// Returns:
//   - *Dialog: the dialog.
func New(deps Deps) *Dialog {
	return &Dialog{
		deps: deps, status: form.Status{Text: "", Tone: form.ToneNone}, folder: form.NewInput(""),
		focus: form.Focus{At: FieldControl, Count: Controls}, gen: 0,
	}
}

// Focus returns the control in focus.
//
// Returns:
//   - int: the control's place in the focus order.
func (d *Dialog) Focus() int {
	return d.focus.At
}

// Land takes in the check of the path. A folder that is there joins the music folders, and the
// dialog closes. Any other path says it names no folder.
//
// Parameters:
//   - msg: the message.
//
// Returns:
//   - tea.Cmd: the write of the music folders, or nil.
//   - bool: whether the dialog closed.
//   - bool: whether the message was the dialog's.
//
//nolint:nonamedreturns // Same-type returns need names.
func (d *Dialog) Land(msg tea.Msg) (cmd tea.Cmd, closed, ok bool) {
	current, mine := dialog.Claim(d, d.gen, msg)
	if !current {
		return nil, false, mine
	}

	checked, isCheck := msg.(checkedMsg)
	if !isCheck {
		return nil, false, false
	}

	if checked.err != nil {
		d.status = form.Status{Text: status.FolderMissingCopy, Tone: form.ToneFailed}

		return nil, false, true
	}

	return d.deps.Keep(checked.root), true, true
}

// Release drops nothing, since a path is no secret.
func (d *Dialog) Release() {}

// Status returns the status line.
//
// Returns:
//   - form.Status: the status line.
func (d *Dialog) Status() form.Status {
	return d.status
}
