// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package playlistname

import (
	"context"

	tea "charm.land/bubbletea/v2"

	"github.com/nicholas-fedor/gofi/internal/tui/components/box"
	"github.com/nicholas-fedor/gofi/internal/tui/components/form"
	"github.com/nicholas-fedor/gofi/internal/tui/overlay/dialog"
	"github.com/nicholas-fedor/gofi/internal/tui/overlay/dialog/status"
)

// nameDeps is what a name dialog calls outside itself.
type nameDeps struct {
	// Save keeps the name, such as by creating the playlist. Its error says why the name was not
	// kept, such as [playlists.ErrExists].
	Save func(ctx context.Context, name string) error
	// Done says what follows a save that went through, such as adding tracks to the playlist.
	Done func(name string) tea.Cmd
	// Run turns work into a command that runs outside the update loop.
	Run func(fn func(ctx context.Context) tea.Msg) tea.Cmd
}

// nameDialog is a dialog with one Name field, for the name of one of gofi's own playlists.
//
// The New playlist dialog creates the playlist, and the Rename playlist dialog renames it. It shows
// over the main panel, as the Playlists boards place it.
//
// A nameDialog holds no lock, so only the update loop may use it. Its save runs outside the loop and
// hands its outcome back as a message for Land.
type nameDialog struct {
	// Entry is the name, with the status line and the focus, which takes the keys, the clicks and
	// the pastes and draws the dialog.
	*form.Entry

	// deps keeps the name and says what follows.
	deps nameDeps
	// busy is the status line while the save runs, such as Creating….
	busy string
	// gen numbers the saves, so the outcome of one the dialog no longer waits for is dropped.
	gen uint64
}

// Copy of the name dialogs, from the New playlist and Rename playlist boards. The status lines
// show on no board.
const (
	// newTitle titles the New playlist dialog.
	newTitle = "New playlist"
	// renameTitle titles the Rename playlist dialog.
	renameTitle = "Rename playlist"
	// createCopy is the New playlist dialog's button.
	createCopy = "Create"
	// creatingCopy is the New playlist dialog's status line while it creates.
	creatingCopy = "Creating…"
	// badNameCopy is the status line of a name gofi does not keep.
	badNameCopy = "Use 1 to 100 characters"
)

// The name dialogs are open dialogs that name their blank rows and show over the main panel.
var (
	_ dialog.Dialog    = (*nameDialog)(nil)
	_ box.GapLister    = (*nameDialog)(nil)
	_ dialog.OverPanel = (*nameDialog)(nil)
)

// newCreate returns the New playlist dialog, its field empty and in focus.
//
// Parameters:
//   - deps: what creates the playlist and says what follows, and how its call runs.
//
// Returns:
//   - *nameDialog: the dialog.
func newCreate(deps nameDeps) *nameDialog {
	return newDialog(deps, newTitle, createCopy, creatingCopy, "")
}

// newRename returns the Rename playlist dialog of a playlist, its name in the field and in
// focus.
//
// Parameters:
//   - deps: what renames the playlist and says what follows, and how its call runs.
//   - name: the playlist's name.
//
// Returns:
//   - *nameDialog: the dialog.
func newRename(deps nameDeps, name string) *nameDialog {
	return newDialog(deps, renameTitle, box.SaveCopy, status.SavingCopy, name)
}

// Land takes in the save. A name kept closes the dialog and starts what follows it. A name
// refused says why.
//
// Parameters:
//   - msg: the message.
//
// Returns:
//   - tea.Cmd: what follows the save, or nil.
//   - bool: whether the dialog closed.
//   - bool: whether the message was the dialog's.
//
//nolint:nonamedreturns // Same-type returns need names.
func (d *nameDialog) Land(msg tea.Msg) (cmd tea.Cmd, closed, ok bool) {
	current, mine := dialog.Claim(d, d.gen, msg)
	if !current {
		return nil, false, mine
	}

	saved, isSave := msg.(savedMsg)
	if !isSave {
		return nil, false, false
	}

	if saved.err != nil {
		d.Status = nameStatus(saved.err)

		return nil, false, true
	}

	return d.deps.Done(saved.name), true, true
}

// OverPanel marks the dialog as one that shows over the main panel.
func (d *nameDialog) OverPanel() {}

// Release drops nothing, since a name is no secret.
func (d *nameDialog) Release() {}

// newDialog returns a name dialog with the focus on its field.
//
// Parameters:
//   - deps: what keeps the name and says what follows, and how its call runs.
//   - title: the title.
//   - action: the button that saves.
//   - busy: the status line while the save runs.
//   - name: the name in the field.
//
// Returns:
//   - *nameDialog: the dialog.
func newDialog(deps nameDeps, title, action, busy, name string) *nameDialog {
	d := &nameDialog{deps: deps, Entry: nil, busy: busy, gen: 0}

	d.Entry = form.NewEntry(title, form.NameCopy, action, name, controlTag, d.keep)

	return d
}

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
