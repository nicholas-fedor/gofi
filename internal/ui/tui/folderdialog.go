// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package tui

import (
	"context"
	"errors"
	"os"

	tea "charm.land/bubbletea/v2"

	"github.com/nicholas-fedor/gofi/internal/settings"
	"github.com/nicholas-fedor/gofi/internal/ui/theme"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/canvas"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/dialog/status"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/keymap"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/layout"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/style"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/widget/dialog"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/widget/form"
)

// folderDialog is the Add folder dialog of the Settings view's Library section: a path to add
// to the music folders, which must name a folder that is there.
//
// A folderDialog holds no lock, so only the update loop may use it. Its check runs outside the
// loop and hands its outcome back as a message for land.
type folderDialog struct {
	// keep adds a folder that is there to the music folders.
	keep func(root string) tea.Cmd
	// run turns work into a command that runs outside the update loop.
	run runFunc
	// status is the status line.
	status form.Status
	// folder is the path.
	folder form.Input
	// focus is the control in focus.
	focus form.Focus
	// gen numbers the checks, so the outcome of one the dialog no longer waits for is dropped.
	gen uint64
}

// folderCheckedMsg delivers whether the path of the Add folder dialog names a folder.
type folderCheckedMsg struct {
	// err is why the path names no folder, or nil.
	err error
	// owner is the dialog that asked.
	owner *folderDialog
	// root is the folder, expanded as the music folders setting stores it.
	root string
	// gen is the check's number.
	gen uint64
}

// Controls of the Add folder dialog, in focus order.
const (
	// folderFieldControl is the Folder field.
	folderFieldControl = iota
	// folderCancelControl is the Cancel button.
	folderCancelControl
	// folderAddControl is the Add button.
	folderAddControl
	// folderControls is how many controls take focus.
	folderControls
)

// Copy of the Add folder dialog, in the voice of the flow dialogs.
const (
	// folderTitle is the dialog's title.
	folderTitle = "Add folder"
	// folderLabelCopy labels the path.
	folderLabelCopy = "Folder"
	// folderWhatCopy names the path in the status line of a field left empty.
	folderWhatCopy = "folder"
	// folderAddCopy is the button that adds the folder.
	folderAddCopy = "Add"
	// removeFolderCopy is the first line of the dialog that asks before a folder is removed.
	removeFolderCopy = "gofi stops scanning this folder."
	// droppedTracksCopy says the removed folder's tracks leave the library, as the rescan of the
	// other folders drops them.
	droppedTracksCopy = "Its tracks leave the library."
	// keptTracksCopy says the tracks stay, as no folder is left to rescan.
	keptTracksCopy = "Its tracks stay in the library."
)

// errNotFolder is returned for a path that names no folder.
var errNotFolder = errors.New("not a folder")

// The Add folder dialog is a flow dialog, and its check is an outcome of its own.
var (
	_ dialog.Dialog    = (*folderDialog)(nil)
	_ dialog.GapLister = (*folderDialog)(nil)
	_ dialog.Outcome   = folderCheckedMsg{}
)

// newFolderDialog returns the dialog with an empty path in focus.
//
// Parameters:
//   - keep: adds a folder that is there to the music folders.
//   - run: turns work into a command that runs outside the update loop.
//
// Returns:
//   - *folderDialog: the dialog.
func newFolderDialog(keep func(root string) tea.Cmd, run runFunc) *folderDialog {
	return &folderDialog{
		keep: keep, run: run, status: form.Status{Text: "", Tone: form.ToneNone}, folder: form.NewInput(""),
		focus: form.Focus{At: folderFieldControl, Count: folderControls}, gen: 0,
	}
}

// Call returns the dialog that asked for the check, and the check's number.
//
// Returns:
//   - any: the dialog.
//   - uint64: the check's number.
func (m folderCheckedMsg) Call() (any, uint64) {
	return m.owner, m.gen
}

// Click focuses the control at a place in the focus order, and presses it when it is a button.
//
// Parameters:
//   - at: the control's place.
//
// Returns:
//   - tea.Cmd: the check, or nil.
//   - bool: whether the dialog closed.
func (d *folderDialog) Click(at int) (tea.Cmd, bool) {
	if at < 0 || at >= folderControls {
		return nil, false
	}

	d.focus.At = at

	return d.press()
}

// Draw draws the dialog in the middle of area: the Folder field, the status line, and Cancel
// and Add at the right.
//
// Parameters:
//   - cv: the canvas to draw on.
//   - area: what the dialog shows over.
//   - pal: the styles to draw with.
func (d *folderDialog) Draw(cv *canvas.Canvas, area *layout.Rect, pal *style.Palette) {
	box := dialog.DrawBox(cv, area, folderTitle, dialog.FormWidth, form.Height(1), pal)
	at := d.focus.At

	form.Draw(cv, &box, []form.Field{{
		Tag: dialog.ControlZone{Index: folderFieldControl}, Input: &d.folder, Label: folderLabelCopy,
		Focused: at == folderFieldControl,
	}}, &d.status, nil, []form.Button{
		{
			Tag: dialog.ControlZone{Index: folderCancelControl}, Label: dialog.CancelCopy, Kind: form.ButtonPlain,
			Focused: at == folderCancelControl,
		},
		{
			Tag: dialog.ControlZone{Index: folderAddControl}, Label: folderAddCopy, Kind: form.ButtonPrimary,
			Focused: at == folderAddControl,
		},
	}, pal)
}

// Gaps returns the dialog's blank rows in the order a short area leaves them out.
//
// Returns:
//   - []int: the rows, as [form.Gaps] gives them.
func (d *folderDialog) Gaps() []int {
	return form.Gaps(1)
}

// Key handles a key press: tab, shift+tab and the up and down arrows move the focus, enter in
// the field or on Add adds the folder, enter on Cancel and esc close the dialog, and every
// other key edits the path.
//
// Parameters:
//   - key: the key press.
//   - text: the text the key types, or "".
//
// Returns:
//   - tea.Cmd: the check, or nil.
//   - bool: whether the dialog closed.
func (d *folderDialog) Key(key, text string) (tea.Cmd, bool) {
	switch {
	case key == keymap.Esc:
		return nil, true
	case key == keymap.Enter:
		return d.press()
	case d.focus.Move(key):
		return nil, false
	case d.focus.At == folderFieldControl:
		if !d.folder.CursorKey(key) && d.folder.Edit(key, text) {
			d.status = form.Status{Text: "", Tone: form.ToneNone}
		}

		return nil, false
	default:
		return nil, false
	}
}

// Land takes in the check of the path: a folder that is there joins the music folders and the
// dialog closes, and any other path says it names no folder.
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

	checked, isCheck := msg.(folderCheckedMsg)
	if !isCheck {
		return nil, false, false
	}

	if checked.err != nil {
		d.status = form.Status{Text: folderMissingCopy, Tone: form.ToneFailed}

		return nil, false, true
	}

	return d.keep(checked.root), true, true
}

// Paste puts pasted text into the path while it has focus.
//
// Parameters:
//   - text: the text.
//
// Returns:
//   - tea.Cmd: nil.
func (d *folderDialog) Paste(text string) tea.Cmd {
	if d.focus.At == folderFieldControl {
		d.folder.Insert(text)

		d.status = form.Status{Text: "", Tone: form.ToneNone}
	}

	return nil
}

// Release drops nothing, since a path is no secret.
func (d *folderDialog) Release() {}

// add checks that the path names a folder, unless it is empty.
//
// Returns:
//   - tea.Cmd: the check, which delivers a folderCheckedMsg, or nil.
func (d *folderDialog) add() tea.Cmd {
	if d.folder.Empty() {
		d.status = form.Status{Text: status.MissingCopy + folderWhatCopy, Tone: form.ToneFailed}

		return nil
	}

	d.gen++

	path, gen := d.folder.Text(), d.gen

	return d.run(func(context.Context) tea.Msg {
		root, err := settings.ExpandPath(path)
		if err == nil {
			info, statErr := os.Stat(root)

			switch {
			case statErr != nil:
				err = statErr
			case !info.IsDir():
				err = errNotFolder
			default:
				// The path names a folder.
			}
		}

		return folderCheckedMsg{err: err, owner: d, root: root, gen: gen}
	})
}

// press presses the control in focus: the field and Add add the folder, and Cancel closes the
// dialog.
//
// Returns:
//   - tea.Cmd: the check, or nil.
//   - bool: whether the dialog closed.
func (d *folderDialog) press() (tea.Cmd, bool) {
	if d.focus.At == folderCancelControl {
		return nil, true
	}

	return d.add(), false
}

// openFolderDialog opens the Add folder dialog over the Settings view, which adds the folder to
// the music folders it shows.
func (m *Model) openFolderDialog() {
	state := m.view.settings
	if state == nil {
		return
	}

	m.openDialog(newFolderDialog(func(root string) tea.Cmd {
		return state.write(libraryPathsKey, append(state.values.folders(), root)...)
	}, m.run))
}

// openRemoveFolder opens the dialog that asks before a music folder is removed, which then
// leaves the music folders the Settings view shows. Its tracks leave the library with it once
// the watch rescans the folders.
//
// Parameters:
//   - folder: the folder.
func (m *Model) openRemoveFolder(folder string) {
	state := m.view.settings
	if state == nil {
		return
	}

	note := keptTracksCopy
	if len(withoutFolder(state.values.folders(), folder)) > 0 {
		note = droppedTracksCopy
	}

	m.openDialog(newSettingsConfirm(removeCopy+" "+homeShort(folder), removeCopy, []confirmLine{
		{text: removeFolderCopy, tone: theme.TextMuted}, {text: note, tone: theme.TextDim},
	}, func() tea.Cmd {
		return state.write(libraryPathsKey, withoutFolder(state.values.folders(), folder)...)
	}))
}
