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

// folderDeps is what the Add folder dialog calls outside itself.
type folderDeps struct {
	// Check resolves the path the user gave as the music folders setting stores it. It fails
	// unless a folder exists at the path, as [settings.ExpandFolder] does. It runs outside the
	// update loop.
	Check func(path string) (string, error)
	// Keep adds a folder that is there to the music folders.
	Keep func(root string) tea.Cmd
	// Run turns work into a command that runs outside the update loop.
	Run func(fn func(ctx context.Context) tea.Msg) tea.Cmd
}

// folderDialog is the Add folder dialog of the Settings view's Library section.
//
// It asks for a path to add to the music folders, and a folder must exist at that path.
//
// A folderDialog holds no lock, so only the update loop may use it. Its check runs outside the loop
// and hands its outcome back as a message for Land.
type folderDialog struct {
	// Entry is the path, with the status line and the focus, which takes the keys, the clicks and
	// the pastes and draws the dialog.
	*form.Entry

	// deps checks the path and keeps the folder.
	deps folderDeps
	// gen numbers the checks, so the outcome of one the dialog no longer waits for is dropped.
	gen uint64
}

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

// The Add folder dialog is an open dialog that lists its blank rows.
var (
	_ dialog.Dialog = (*folderDialog)(nil)
	_ box.GapLister = (*folderDialog)(nil)
)

// newDialog returns the dialog with an empty path in focus.
//
// Parameters:
//   - deps: what checks the path and keeps the folder, and how the check runs.
//
// Returns:
//   - *folderDialog: the dialog.
func newDialog(deps folderDeps) *folderDialog {
	d := &folderDialog{deps: deps, Entry: nil, gen: 0}

	d.Entry = form.NewEntry(title, labelCopy, addCopy, "", controlTag, d.add)

	return d
}

// Land takes in the check of the path. A folder that is there joins the music folders, and the
// dialog closes. For any other path the status line says "Folder not found".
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
func (d *folderDialog) Land(msg tea.Msg) (cmd tea.Cmd, closed, ok bool) {
	current, mine := dialog.Claim(d, d.gen, msg)
	if !current {
		return nil, false, mine
	}

	checked, isCheck := msg.(checkedMsg)
	if !isCheck {
		return nil, false, false
	}

	if checked.err != nil {
		d.Status = form.Status{Text: status.FolderMissingCopy, Tone: form.ToneFailed}

		return nil, false, true
	}

	return d.deps.Keep(checked.root), true, true
}

// Release drops nothing, since a path is no secret.
func (d *folderDialog) Release() {}

// controlTag tags the zone of the entry's control at a place in the focus order, which a click
// hands back to the dialog's Click.
//
// Parameters:
//   - control: the control's place.
//
// Returns:
//   - any: the tag.
func controlTag(control int) any {
	return dialog.ControlZone{Index: control}
}
