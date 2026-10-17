// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package tui

import (
	"context"
	"strings"

	tea "charm.land/bubbletea/v2"

	"github.com/nicholas-fedor/gofi/internal/ui/tui/canvas"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/keymap"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/layout"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/style"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/widget/dialog"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/widget/form"
)

// soundcloudRenameDialog is the Edit dialog of a SoundCloud source: its name alone, since
// SoundCloud keeps the rest and Sign in on its card signs in to it again.
//
// A soundcloudRenameDialog holds no lock, so only the update loop may use it. Its calls run
// outside the loop and hand their outcome back as messages for land.
type soundcloudRenameDialog struct {
	// adder saves the new name.
	adder soundcloudAdder
	// run turns work into a command that runs outside the update loop.
	run runFunc
	// source is the source as the dialog opened, which keeps its sign-in under the new name.
	source Source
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

// soundcloudRenamedMsg delivers the outcome of renaming a SoundCloud source. A renamed source
// changes the sources whether its dialog still shows or not.
type soundcloudRenamedMsg struct {
	// err is the failure, or nil.
	err error
	// owner is the dialog that asked.
	owner *soundcloudRenameDialog
	// src is the source under its new name.
	src Source
	// gen is the call's number.
	gen uint64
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

// The dialog is a flow dialog, and its call is an outcome of its own.
var (
	_ dialog.Dialog    = (*soundcloudRenameDialog)(nil)
	_ dialog.GapLister = (*soundcloudRenameDialog)(nil)
	_ outcome          = soundcloudRenamedMsg{}
)

// newSoundCloudRename returns the Edit dialog of a SoundCloud source, with its name filled in
// and in focus.
//
// Parameters:
//   - adder: saves the new name.
//   - run: turns work into a command that runs outside the update loop.
//   - src: the source.
//
// Returns:
//   - *soundcloudRenameDialog: the dialog.
func newSoundCloudRename(adder soundcloudAdder, run runFunc, src *Source) *soundcloudRenameDialog {
	return &soundcloudRenameDialog{
		adder: adder, run: run, source: *src, title: editTitleCopy + src.Name,
		status: form.Status{Text: "", Tone: form.ToneNone}, name: form.NewInput(src.Name),
		focus: form.Focus{At: renameNameControl, Count: renameControls}, gen: 0, saving: false,
	}
}

// call returns the dialog that asked for the rename, and the call's number.
//
// Returns:
//   - any: the dialog.
//   - uint64: the call's number.
func (m soundcloudRenamedMsg) call() (any, uint64) {
	return m.owner, m.gen
}

// Click focuses the control at a place in the focus order, and presses it when it is a button.
//
// Parameters:
//   - at: the control's place in the focus order.
//
// Returns:
//   - tea.Cmd: the command the press starts, or nil.
//   - bool: whether the dialog closed.
func (d *soundcloudRenameDialog) Click(at int) (tea.Cmd, bool) {
	if at < 0 || at >= renameControls {
		return nil, false
	}

	d.focus.At = at
	if at == renameNameControl {
		return nil, false
	}

	return d.press()
}

// Draw draws the dialog in the middle of area: the Name field, the status line, and Cancel and
// Save at the right.
//
// Parameters:
//   - cv: the canvas to draw on.
//   - area: what the dialog shows over.
//   - pal: the styles to draw with.
func (d *soundcloudRenameDialog) Draw(cv *canvas.Canvas, area *layout.Rect, pal *style.Palette) {
	box := dialog.DrawBox(cv, area, d.title, subsonicWidth, form.Height(renameFields), pal)
	at := d.focus.At

	form.Draw(cv, &box, []form.Field{{
		Tag: formZone{index: renameNameControl}, Input: &d.name, Label: stationNameCopy,
		Focused: at == renameNameControl,
	}}, &d.status, nil, []form.Button{
		{
			Tag: formZone{index: renameCancelControl}, Label: dialog.CancelCopy, Kind: form.ButtonPlain,
			Focused: at == renameCancelControl,
		},
		{
			Tag: formZone{index: renameSaveControl}, Label: saveCopy, Kind: form.ButtonPrimary,
			Focused: at == renameSaveControl,
		},
	}, pal)
}

// Gaps returns the dialog's blank rows in the order a short area leaves them out.
//
// Returns:
//   - []int: the rows, as [form.Gaps] gives them.
func (d *soundcloudRenameDialog) Gaps() []int {
	return form.Gaps(renameFields)
}

// Key handles a key press: tab, shift+tab and the up and down arrows move the focus, enter
// presses the control in focus, the Name field's enter saves, and esc closes the dialog, as
// Cancel does. Every other key edits the name while it has focus.
//
// Parameters:
//   - key: the key press.
//   - text: the text the key types, or "".
//
// Returns:
//   - tea.Cmd: the command the key starts, or nil.
//   - bool: whether the dialog closed.
func (d *soundcloudRenameDialog) Key(key, text string) (tea.Cmd, bool) {
	switch {
	case key == keymap.Esc:
		return nil, true
	case key == keymap.Enter:
		return d.press()
	case d.focus.Move(key):
		return nil, false
	default:
		if d.focus.At == renameNameControl && !d.name.CursorKey(key) && d.name.Edit(key, text) {
			d.status = form.Status{Text: "", Tone: form.ToneNone}
		}

		return nil, false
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
func (d *soundcloudRenameDialog) Land(msg tea.Msg) (cmd tea.Cmd, closed, ok bool) {
	current, mine := claim(d, d.gen, msg)
	if !current {
		return nil, false, mine
	}

	renamed, isRename := msg.(soundcloudRenamedMsg)
	if !isRename {
		return nil, false, false
	}

	d.saving = false

	if renamed.err == nil {
		return nil, true, true
	}

	d.status = failedStatus(renamed.err)

	return nil, false, true
}

// Paste puts pasted text into the name while it has focus.
//
// Parameters:
//   - text: the text.
//
// Returns:
//   - tea.Cmd: nil.
func (d *soundcloudRenameDialog) Paste(text string) tea.Cmd {
	if d.focus.At == renameNameControl {
		d.name.Insert(text)

		d.status = form.Status{Text: "", Tone: form.ToneNone}
	}

	return nil
}

// Release drops nothing, since the dialog holds no secret.
func (*soundcloudRenameDialog) Release() {}

// press presses the control in focus: the Name field and Save save the name, and Cancel closes
// the dialog.
//
// Returns:
//   - tea.Cmd: the save, or nil.
//   - bool: whether the dialog closed.
func (d *soundcloudRenameDialog) press() (tea.Cmd, bool) {
	switch d.focus.At {
	case renameNameControl, renameSaveControl:
		return d.save()
	case renameCancelControl:
		return nil, true
	default:
		return nil, false
	}
}

// save starts saving the new name, unless a save is in flight or the name is empty. A name that
// did not change closes the dialog at once.
//
// Returns:
//   - tea.Cmd: the save, which delivers a soundcloudRenamedMsg, or nil.
//   - bool: whether the dialog closed.
func (d *soundcloudRenameDialog) save() (tea.Cmd, bool) {
	name := strings.TrimSpace(d.name.Text())

	switch {
	case d.saving:
		return nil, false
	case name == "":
		d.status = form.Status{Text: missingCopy + nameWhatCopy, Tone: form.ToneFailed}

		return nil, false
	case name == d.source.Name:
		return nil, true
	default:
	}

	d.saving, d.gen = true, d.gen+1
	d.status = form.Status{Text: savingCopy, Tone: form.ToneBusy}

	adder, gen, src := d.adder, d.gen, d.source

	return d.run(func(ctx context.Context) tea.Msg {
		acct, err := adder.RenameSoundCloud(ctx, src.Key, name)
		if err == nil {
			src.Name = soundcloudName(acct.Name)
		}

		return soundcloudRenamedMsg{err: err, owner: d, src: src, gen: gen}
	}), false
}
