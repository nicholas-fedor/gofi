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
)

// plexEditDialog is the Edit dialog of a Plex server: its name, and Link again, which hands over
// to the Link Plex dialog that signs in to the server again, since plex.tv keeps the rest.
//
// A plexEditDialog holds no lock, so only the update loop may use it. Its calls run outside the
// loop and hand their outcome back as messages for land.
type plexEditDialog struct {
	// editor saves the new name.
	editor SourceEditor
	// run turns work into a command that runs outside the update loop.
	run runFunc
	// source is the key of the server.
	source string
	// title is the dialog's title, Edit and the server's name.
	title string
	// was is the server's name as the dialog opened.
	was string
	// status is the status line.
	status flowStatus
	// name is the server's name.
	name textField
	// focus is the control in focus.
	focus focusRing
	// gen numbers the calls, so the outcome of one the dialog no longer waits for is dropped.
	gen uint64
	// saving reports whether a save is in flight.
	saving bool
}

// Controls of the Edit dialog of a Plex server, in focus order.
const (
	// plexEditNameControl is the Name field.
	plexEditNameControl = iota
	// plexEditLinkControl is the Link again button.
	plexEditLinkControl
	// plexEditCancelControl is the Cancel button.
	plexEditCancelControl
	// plexEditSaveControl is the Save button.
	plexEditSaveControl
	// plexEditControls is how many controls take focus.
	plexEditControls
)

// Copy and layout of the Edit dialog of a Plex server.
const (
	// linkAgainCopy is the button that links the server again through plex.tv.
	linkAgainCopy = "Link again"
	// plexEditFields is how many fields the dialog asks for.
	plexEditFields = 1
)

// The dialog is a flow dialog.
var _ flowDialog = (*plexEditDialog)(nil)

// newPlexEdit returns the Edit dialog of a Plex server, with its name filled in and in focus.
//
// Parameters:
//   - editor: saves the new name.
//   - run: turns work into a command that runs outside the update loop.
//   - src: the server, by key and name.
//
// Returns:
//   - *plexEditDialog: the dialog.
func newPlexEdit(editor SourceEditor, run runFunc, src *Source) *plexEditDialog {
	return &plexEditDialog{
		editor: editor, run: run, source: src.Key, title: editTitleCopy + src.Name, was: src.Name,
		status: flowStatus{text: "", tone: toneNone}, name: newTextField(src.Name),
		focus: focusRing{at: plexEditNameControl, count: plexEditControls}, gen: 0, saving: false,
	}
}

// click focuses the control at a place in the focus order, and presses it when it is a button,
// as enter does.
//
// Parameters:
//   - at: the control's place in the focus order.
//
// Returns:
//   - tea.Cmd: the command the press starts, or nil.
//   - bool: whether the dialog closed.
func (d *plexEditDialog) click(at int) (tea.Cmd, bool) {
	if at < 0 || at >= plexEditControls {
		return nil, false
	}

	d.focus.at = at
	if at == plexEditNameControl {
		return nil, false
	}

	return d.press()
}

// draw draws the dialog in the middle of area: the Name field, the status line, Link again at the
// left, and Cancel and Save at the right.
//
// Parameters:
//   - cv: the canvas to draw on.
//   - area: what the dialog shows over.
//   - pal: the styles to draw with.
func (d *plexEditDialog) draw(cv *canvas.Canvas, area *layout.Rect, pal *style.Palette) {
	box := drawFlowDialog(cv, area, d.title, subsonicWidth, formHeight(plexEditFields), pal)
	at := d.focus.at

	drawForm(cv, &box, []formField{{
		tag: formZone{index: plexEditNameControl}, field: &d.name, label: stationNameCopy,
		focused: at == plexEditNameControl,
	}}, &d.status,
		[]button{{
			tag: formZone{index: plexEditLinkControl}, label: linkAgainCopy, kind: buttonSecondary,
			focused: at == plexEditLinkControl,
		}},
		[]button{
			{
				tag: formZone{index: plexEditCancelControl}, label: cancelCopy, kind: buttonPlain,
				focused: at == plexEditCancelControl,
			},
			{
				tag: formZone{index: plexEditSaveControl}, label: saveCopy, kind: buttonPrimary,
				focused: at == plexEditSaveControl,
			},
		}, pal)
}

// gaps returns the dialog's blank rows in the order a short area leaves them out.
//
// Returns:
//   - []int: the rows, as formGaps gives them.
func (d *plexEditDialog) gaps() []int {
	return formGaps(plexEditFields)
}

// key handles a key press: tab, shift+tab and the up and down arrows move the focus, enter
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
func (d *plexEditDialog) key(key, text string) (tea.Cmd, bool) {
	switch {
	case key == keymap.Esc:
		return nil, true
	case key == keymap.Enter:
		return d.press()
	case d.focus.move(key):
		return nil, false
	default:
		if d.focus.at == plexEditNameControl && !d.name.cursorKey(key) && d.name.edit(key, text) {
			d.status = flowStatus{text: "", tone: toneNone}
		}

		return nil, false
	}
}

// land takes in the outcome of the dialog's save. An outcome the dialog no longer waits for is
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
func (d *plexEditDialog) land(msg tea.Msg) (cmd tea.Cmd, closed, ok bool) {
	current, mine := claim(d, d.gen, msg)
	if !current {
		return nil, false, mine
	}

	edited, isEdit := msg.(sourceEditedMsg)
	if !isEdit {
		return nil, false, false
	}

	d.saving = false

	if edited.err == nil {
		return nil, true, true
	}

	d.status = failedStatus(edited.err)

	return nil, false, true
}

// paste puts pasted text into the name while it has focus.
//
// Parameters:
//   - text: the text.
//
// Returns:
//   - tea.Cmd: nil.
func (d *plexEditDialog) paste(text string) tea.Cmd {
	if d.focus.at == plexEditNameControl {
		d.name.insert(text)

		d.status = flowStatus{text: "", tone: toneNone}
	}

	return nil
}

// press presses the control in focus: the Name field and Save save the name, Link again closes
// the dialog and asks for the Link Plex dialog of the server, and Cancel closes the dialog.
//
// Returns:
//   - tea.Cmd: the save, the command delivering a signInMsg, or nil.
//   - bool: whether the dialog closed.
func (d *plexEditDialog) press() (tea.Cmd, bool) {
	switch d.focus.at {
	case plexEditNameControl, plexEditSaveControl:
		return d.save()
	case plexEditLinkControl:
		key := d.source

		return func() tea.Msg { return signInMsg{key: key} }, true
	case plexEditCancelControl:
		return nil, true
	default:
		return nil, false
	}
}

// release drops nothing, since the dialog holds no secret.
func (*plexEditDialog) release() {}

// save starts saving the new name, unless a save is in flight or the name is empty. A name that
// did not change closes the dialog at once.
//
// Returns:
//   - tea.Cmd: the save, which delivers a sourceEditedMsg, or nil.
//   - bool: whether the dialog closed.
func (d *plexEditDialog) save() (tea.Cmd, bool) {
	name := strings.TrimSpace(d.name.text())

	switch {
	case d.saving:
		return nil, false
	case name == "":
		d.status = flowStatus{text: missingCopy + nameWhatCopy, tone: toneFailed}

		return nil, false
	case name == d.was:
		return nil, true
	default:
	}

	d.saving, d.gen = true, d.gen+1
	d.status = flowStatus{text: savingCopy, tone: toneBusy}

	editor, gen, key := d.editor, d.gen, d.source

	return d.run(func(ctx context.Context) tea.Msg {
		conn, err := editor.RenameSource(ctx, key, name)

		return sourceEditedMsg{err: err, owner: d, conn: conn, gen: gen}
	}), false
}
