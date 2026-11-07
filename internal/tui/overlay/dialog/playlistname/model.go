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

// Deps is what a name dialog calls outside itself.
type Deps struct {
	// Save keeps the name, such as by creating the playlist. Its error says why the name was not
	// kept, such as [playlists.ErrExists].
	Save func(ctx context.Context, name string) error
	// Done says what follows a save that went through, such as adding tracks to the playlist.
	Done func(name string) tea.Cmd
	// Run turns work into a command that runs outside the update loop.
	Run func(fn func(ctx context.Context) tea.Msg) tea.Cmd
}

// Dialog is a dialog with one Name field, which names one of gofi's own playlists. The New
// playlist dialog creates the playlist, and the Rename playlist dialog renames it. It shows over
// the main panel, as the Playlists boards place it.
//
// A Dialog holds no lock, so only the update loop may use it. Its save runs outside the loop and
// hands its outcome back as a message for Land.
type Dialog struct {
	// deps keeps the name and says what follows.
	deps Deps
	// status is the status line.
	status form.Status
	// title is the dialog's title, such as New playlist.
	title string
	// action names the button that saves, such as Create.
	action string
	// busy is the status line while the save runs, such as Creating….
	busy string
	// name is the field.
	name form.Input
	// focus is the control in focus.
	focus form.Focus
	// gen numbers the saves, so the outcome of one the dialog no longer waits for is dropped.
	gen uint64
}

// Controls of a name dialog in focus order. [Dialog.Click] and the dialog's
// [dialog.ControlZone] tags count in this order.
const (
	// FieldControl is the Name field.
	FieldControl = iota
	// CancelControl is the Cancel button.
	CancelControl
	// SaveControl is the button that saves.
	SaveControl
	// Controls is how many controls take focus.
	Controls
)

// Copy of the name dialogs, from the New playlist and Rename playlist boards. The status lines
// show on no board.
const (
	// NewTitle titles the New playlist dialog.
	NewTitle = "New playlist"
	// RenameTitle titles the Rename playlist dialog.
	RenameTitle = "Rename playlist"
	// createCopy is the New playlist dialog's button.
	createCopy = "Create"
	// creatingCopy is the New playlist dialog's status line while it creates.
	creatingCopy = "Creating…"
	// badNameCopy is the status line of a name gofi does not keep.
	badNameCopy = "Use 1 to 100 characters"
)

// The name dialogs are open dialogs that name their blank rows and show over the main panel.
var (
	_ dialog.Dialog    = (*Dialog)(nil)
	_ box.GapLister    = (*Dialog)(nil)
	_ dialog.OverPanel = (*Dialog)(nil)
)

// NewCreate returns the New playlist dialog, its field empty and in focus.
//
// Parameters:
//   - deps: what creates the playlist and says what follows, and how its call runs.
//
// Returns:
//   - *Dialog: the dialog.
func NewCreate(deps Deps) *Dialog {
	return newDialog(deps, NewTitle, createCopy, creatingCopy, "")
}

// NewRename returns the Rename playlist dialog of a playlist, its name in the field and in
// focus.
//
// Parameters:
//   - deps: what renames the playlist and says what follows, and how its call runs.
//   - name: the playlist's name.
//
// Returns:
//   - *Dialog: the dialog.
func NewRename(deps Deps, name string) *Dialog {
	return newDialog(deps, RenameTitle, box.SaveCopy, status.SavingCopy, name)
}

// Focus returns the control in focus.
//
// Returns:
//   - int: the control's place in the focus order.
func (d *Dialog) Focus() int {
	return d.focus.At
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
func (d *Dialog) Land(msg tea.Msg) (cmd tea.Cmd, closed, ok bool) {
	current, mine := dialog.Claim(d, d.gen, msg)
	if !current {
		return nil, false, mine
	}

	saved, isSave := msg.(savedMsg)
	if !isSave {
		return nil, false, false
	}

	if saved.err != nil {
		d.status = nameStatus(saved.err)

		return nil, false, true
	}

	return d.deps.Done(saved.name), true, true
}

// Name returns the name in the field.
//
// Returns:
//   - string: the name.
func (d *Dialog) Name() string {
	return d.name.Text()
}

// OverPanel marks the dialog as one that shows over the main panel.
func (d *Dialog) OverPanel() {}

// Release drops nothing, since a name is no secret.
func (d *Dialog) Release() {}

// Status returns the status line.
//
// Returns:
//   - form.Status: the status line.
func (d *Dialog) Status() form.Status {
	return d.status
}

// Title returns the dialog's title.
//
// Returns:
//   - string: New playlist, or Rename playlist.
func (d *Dialog) Title() string {
	return d.title
}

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
//   - *Dialog: the dialog.
func newDialog(deps Deps, title, action, busy, name string) *Dialog {
	return &Dialog{
		deps: deps, status: form.Status{Text: "", Tone: form.ToneNone}, title: title, action: action, busy: busy,
		name: form.NewInput(name), focus: form.Focus{At: FieldControl, Count: Controls}, gen: 0,
	}
}
