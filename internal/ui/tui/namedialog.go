// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package tui

import (
	"context"
	"errors"

	tea "charm.land/bubbletea/v2"

	"github.com/nicholas-fedor/gofi/internal/library/playlists"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/canvas"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/keymap"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/layout"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/style"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/widget/dialog"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/widget/form"
)

// nameDialog is a dialog with one Name field, which names one of gofi's own playlists: the New
// playlist dialog, which creates it, and the Rename playlist dialog, which renames it. It shows
// over the main panel, as the Playlists boards place it.
//
// A nameDialog holds no lock, so only the update loop may use it. Its save runs outside the loop
// and hands its outcome back as a message for land.
type nameDialog struct {
	// save keeps the name, such as by creating the playlist.
	save func(ctx context.Context, name string) error
	// done says what follows a save that went through, such as adding tracks to the playlist.
	done func(name string) tea.Cmd
	// run turns work into a command that runs outside the update loop.
	run runFunc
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

// nameSavedMsg delivers how a name dialog's save went.
type nameSavedMsg struct {
	// err is why the name was not kept, or nil.
	err error
	// owner is the dialog that asked.
	owner *nameDialog
	// name is the name as the dialog sent it.
	name string
	// gen is the save's number.
	gen uint64
}

// panelDialog is a flow dialog that shows over the main panel rather than over the screen, as
// the dialogs of gofi's own playlists do.
type panelDialog interface {
	// overPanel marks the dialog.
	overPanel()
}

// panelConfirm is a confirm dialog that shows over the main panel, such as the one that asks
// before one of gofi's own playlists is deleted.
type panelConfirm struct {
	// settingsConfirm is the dialog.
	*settingsConfirm
}

// Controls of a name dialog, in focus order.
const (
	// nameFieldControl is the Name field.
	nameFieldControl = iota
	// nameCancelControl is the Cancel button.
	nameCancelControl
	// nameSaveControl is the button that saves.
	nameSaveControl
	// nameControls is how many controls take focus.
	nameControls
)

// Copy of the name dialogs, from the New playlist and Rename playlist boards. The status lines
// show on no board.
const (
	// nameWhatCopy names the field in the status line of a field left empty.
	nameWhatCopy = "name"
	// nameTakenCopy is the status line of a name another playlist has.
	nameTakenCopy = "That name is taken"
	// nameBadCopy is the status line of a name gofi does not keep.
	nameBadCopy = "Use 1 to 100 characters"
)

// The name dialogs are flow dialogs, and their saves are outcomes of their own. Both they and the
// confirm dialog of a delete show over the main panel.
var (
	_ dialog.Dialog = (*nameDialog)(nil)
	_ outcome       = nameSavedMsg{}
	_ panelDialog   = (*nameDialog)(nil)
	_ panelDialog   = panelConfirm{settingsConfirm: nil}
)

// call returns the dialog that asked for the save, and the save's number.
//
// Returns:
//   - any: the dialog.
//   - uint64: the save's number.
func (m nameSavedMsg) call() (any, uint64) {
	return m.owner, m.gen
}

// Click focuses the control at a place in the focus order, and presses it when it is a button.
//
// Parameters:
//   - at: the control's place.
//
// Returns:
//   - tea.Cmd: the save, or nil.
//   - bool: whether the dialog closed.
func (d *nameDialog) Click(at int) (tea.Cmd, bool) {
	if at < 0 || at >= nameControls {
		return nil, false
	}

	d.focus.At = at

	return d.press()
}

// Draw draws the dialog in the middle of area: the Name field, the status line, and Cancel and
// the save at the right.
//
// Parameters:
//   - cv: the canvas to draw on.
//   - area: what the dialog shows over.
//   - pal: the styles to draw with.
func (d *nameDialog) Draw(cv *canvas.Canvas, area *layout.Rect, pal *style.Palette) {
	box := dialog.DrawBox(cv, area, d.title, subsonicWidth, form.Height(1), pal)
	at := d.focus.At

	form.Draw(cv, &box, []form.Field{{
		Tag: formZone{index: nameFieldControl}, Input: &d.name, Label: stationNameCopy,
		Focused: at == nameFieldControl,
	}}, &d.status, nil, []form.Button{
		{
			Tag: formZone{index: nameCancelControl}, Label: dialog.CancelCopy, Kind: form.ButtonPlain,
			Focused: at == nameCancelControl,
		},
		{
			Tag: formZone{index: nameSaveControl}, Label: d.action, Kind: form.ButtonPrimary,
			Focused: at == nameSaveControl,
		},
	}, pal)
}

// Gaps returns the dialog's blank rows in the order a short area leaves them out.
//
// Returns:
//   - []int: the rows, as [form.Gaps] gives them.
func (d *nameDialog) Gaps() []int {
	return form.Gaps(1)
}

// Key handles a key press: tab, shift+tab and the up and down arrows move the focus, enter in
// the field or on the save saves the name, enter on Cancel and esc close the dialog, and every
// other key edits the name.
//
// Parameters:
//   - key: the key press.
//   - text: the text the key types, or "".
//
// Returns:
//   - tea.Cmd: the save, or nil.
//   - bool: whether the dialog closed.
func (d *nameDialog) Key(key, text string) (tea.Cmd, bool) {
	switch {
	case key == keymap.Esc:
		return nil, true
	case key == keymap.Enter:
		return d.press()
	case d.focus.Move(key):
		return nil, false
	case d.focus.At == nameFieldControl:
		if !d.name.CursorKey(key) && d.name.Edit(key, text) {
			d.status = form.Status{Text: "", Tone: form.ToneNone}
		}

		return nil, false
	default:
		return nil, false
	}
}

// Land takes in the save: a name kept closes the dialog and starts what follows it, and a name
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
	current, mine := claim(d, d.gen, msg)
	if !current {
		return nil, false, mine
	}

	saved, isSave := msg.(nameSavedMsg)
	if !isSave {
		return nil, false, false
	}

	if saved.err != nil {
		d.status = nameStatus(saved.err)

		return nil, false, true
	}

	return d.done(saved.name), true, true
}

// Paste puts pasted text into the name while it has focus.
//
// Parameters:
//   - text: the text.
//
// Returns:
//   - tea.Cmd: nil.
func (d *nameDialog) Paste(text string) tea.Cmd {
	if d.focus.At == nameFieldControl {
		d.name.Insert(text)

		d.status = form.Status{Text: "", Tone: form.ToneNone}
	}

	return nil
}

// Release drops nothing, since a name is no secret.
func (d *nameDialog) Release() {}

// keep saves the name outside the update loop, unless it is empty.
//
// Returns:
//   - tea.Cmd: the save, which delivers a nameSavedMsg, or nil.
func (d *nameDialog) keep() tea.Cmd {
	if d.name.Empty() {
		d.status = form.Status{Text: missingCopy + nameWhatCopy, Tone: form.ToneFailed}

		return nil
	}

	d.gen++

	d.status = form.Status{Text: d.busy, Tone: form.ToneBusy}

	name, gen, save := d.name.Text(), d.gen, d.save

	return d.run(func(ctx context.Context) tea.Msg {
		return nameSavedMsg{err: save(ctx, name), owner: d, name: name, gen: gen}
	})
}

// overPanel marks the dialog as one that shows over the main panel.
func (d *nameDialog) overPanel() {}

// press presses the control in focus: the field and the save save the name, and Cancel closes
// the dialog.
//
// Returns:
//   - tea.Cmd: the save, or nil.
//   - bool: whether the dialog closed.
func (d *nameDialog) press() (tea.Cmd, bool) {
	if d.focus.At == nameCancelControl {
		return nil, true
	}

	return d.keep(), false
}

// overPanel marks the dialog as one that shows over the main panel.
func (panelConfirm) overPanel() {}

// nameStatus returns the status line of a name gofi did not keep: one another playlist has, one
// it does not keep, or the failure.
//
// Parameters:
//   - err: why the name was not kept.
//
// Returns:
//   - form.Status: the status line.
func nameStatus(err error) form.Status {
	switch {
	case errors.Is(err, playlists.ErrExists):
		return form.Status{Text: nameTakenCopy, Tone: form.ToneFailed}
	case errors.Is(err, playlists.ErrBadName):
		return form.Status{Text: nameBadCopy, Tone: form.ToneFailed}
	default:
		return failedStatus(err)
	}
}
