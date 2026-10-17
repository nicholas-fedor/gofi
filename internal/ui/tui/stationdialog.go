// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package tui

import (
	tea "charm.land/bubbletea/v2"

	"github.com/nicholas-fedor/gofi/internal/ui/tui/dialog/status"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/keymap"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/widget/dialog"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/widget/form"
)

// stationDialog is the Add station dialog, which the Radio view's n and the first run's Radio
// button open, and the Edit station dialog, which the Radio view's e opens on the station under
// the cursor: the station's name, stream URL, genre and country, drawn as the Add Navidrome /
// Subsonic dialog is.
//
// A stationDialog holds no lock, so only the update loop may use it. Its calls run outside the
// loop and hand their outcomes back as messages for land.
type stationDialog struct {
	// adder adds the station, in the Add station dialog.
	adder stationAdder
	// editor saves the station, in the Edit station dialog, or is nil in the Add station dialog.
	editor StationEditor
	// run turns work into a command that runs outside the update loop.
	run runFunc
	// status is the status line.
	status form.Status
	// name is the station's name.
	name form.Input
	// url is the stream address.
	url form.Input
	// genre is the station's genre.
	genre form.Input
	// country is the station's country code.
	country form.Input
	// station is the station the Edit station dialog edits, as it was when the dialog opened, or
	// the zero station in the Add station dialog.
	station radioStation
	// focus is the control in focus.
	focus form.Focus
	// gen numbers the calls, so the outcome of a call older than the last one is dropped.
	gen uint64
	// busy reports whether an add or a save is in flight.
	busy bool
}

// stationButton is a button of the station dialogs.
type stationButton int

// stationAddedMsg delivers the outcome of adding a station. A station that was added shows in
// the Radio view whether its dialog still shows or not.
type stationAddedMsg struct {
	// err is the failure, or nil.
	err error
	// owner is the dialog that asked, which alone takes the outcome.
	owner *stationDialog
	// gen is the add's number.
	gen uint64
}

// stationSavedMsg delivers the outcome of saving a station the Edit station dialog changed. A
// station that was saved shows in the Radio view whether its dialog still shows or not.
type stationSavedMsg struct {
	// err is the failure, or nil.
	err error
	// owner is the dialog that asked, which alone takes the outcome.
	owner *stationDialog
	// gen is the save's number.
	gen uint64
}

// stationRemoveAskMsg asks for the dialog that confirms the removal of a station, which the Edit
// station dialog's Remove button opens in its place.
type stationRemoveAskMsg struct {
	// station is the station to remove.
	station radioStation
}

// Fields of the station dialogs, in focus order. The buttons follow them.
const (
	// stationNameControl is the Name field.
	stationNameControl = iota
	// stationURLControl is the Stream URL field.
	stationURLControl
	// stationGenreControl is the Genre field.
	stationGenreControl
	// stationCountryControl is the Country field.
	stationCountryControl
	// stationFields is how many fields the dialogs hold.
	stationFields
)

// Buttons of the station dialogs.
const (
	// stationCancel closes the dialog.
	stationCancel stationButton = iota + 1
	// stationConfirm adds the station, or saves it.
	stationConfirm
	// stationRemove asks to remove the station, in the Edit station dialog.
	stationRemove
)

// Copy of the station dialogs, from the Add station and Edit station boards.
const (
	// addStationCopy is the Add station dialog's title and the button that adds the station.
	addStationCopy = "Add station"
	// editStationCopy is the Edit station dialog's title.
	editStationCopy = "Edit station"
	// streamURLCopy labels the stream address.
	streamURLCopy = "Stream URL"
	// genreCopy labels the station's genre.
	genreCopy = "Genre (optional)"
	// countryCopy labels the station's country code.
	countryCopy = "Country (optional)"
)

// The dialog is an open dialog that names its blank rows, and its add names it.
var (
	_ dialog.Dialog    = (*stationDialog)(nil)
	_ dialog.GapLister = (*stationDialog)(nil)
	_ dialog.Outcome   = stationAddedMsg{}
)

// Call returns the dialog that asked for an add of a station, and the call's number.
//
// Returns:
//   - any: the dialog.
//   - uint64: the call's number.
func (m stationAddedMsg) Call() (any, uint64) {
	return m.owner, m.gen
}

// newStationDialog returns the Add station dialog with empty fields and the focus on the name.
//
// Parameters:
//   - adder: adds the station.
//   - run: turns work into a command that runs outside the update loop.
//
// Returns:
//   - *stationDialog: the dialog.
func newStationDialog(adder stationAdder, run runFunc) *stationDialog {
	station := &stationDialog{
		adder: adder, editor: nil, run: run, station: noStation(), status: form.Status{Text: "", Tone: form.ToneNone},
		name: form.NewInput(""), url: form.NewInput(""), genre: form.NewInput(""), country: form.NewInput(""),
		focus: form.Focus{At: stationNameControl, Count: 0}, gen: 0, busy: false,
	}

	station.focus.Count = stationFields + len(station.buttons())

	return station
}

// newEditStationDialog returns the Edit station dialog of a station, its fields filled in and the
// focus on the name.
//
// Parameters:
//   - editor: saves the station.
//   - run: turns work into a command that runs outside the update loop.
//   - station: the station.
//
// Returns:
//   - *stationDialog: the dialog.
func newEditStationDialog(editor StationEditor, run runFunc, station *radioStation) *stationDialog {
	edit := newStationDialog(editor, run)

	edit.editor, edit.station = editor, *station
	edit.name, edit.url = form.NewInput(station.name), form.NewInput(station.url)
	edit.genre, edit.country = form.NewInput(station.genre), form.NewInput(station.country)
	edit.focus.Count = stationFields + len(edit.buttons())

	return edit
}

// Click focuses the control at a place in the focus order, and presses it when it is a button,
// as enter does.
//
// Parameters:
//   - at: the control's place in the focus order.
//
// Returns:
//   - tea.Cmd: the call the button starts, or nil.
//   - bool: whether the dialog closed.
func (d *stationDialog) Click(at int) (tea.Cmd, bool) {
	if at < 0 || at >= d.focus.Count {
		return nil, false
	}

	d.focus.At = at
	if d.field() != nil {
		return nil, false
	}

	return d.press()
}

// Gaps returns the dialog's blank rows in the order a short area leaves them out.
//
// Returns:
//   - []int: the rows, as [form.Gaps] gives them for its three rows of fields.
func (d *stationDialog) Gaps() []int {
	return form.Gaps(stationFieldRows)
}

// Key handles a key press as the Add Navidrome / Subsonic dialog does: the focus keys, enter on
// the control in focus, and esc to close. Enter in the Name field moves on to the Stream URL,
// and enter in a later field adds or saves the station, as its button does.
//
// Parameters:
//   - key: the key press.
//   - text: the text the key types, or "".
//
// Returns:
//   - tea.Cmd: the call the key starts, or nil.
//   - bool: whether the dialog closed.
func (d *stationDialog) Key(key, text string) (tea.Cmd, bool) {
	switch {
	case key == keymap.Esc:
		return nil, true
	case key == keymap.Enter:
		return d.press()
	case d.focus.Move(key):
		return nil, false
	default:
		field := d.field()
		if field != nil && !field.CursorKey(key) && field.Edit(key, text) {
			d.status = form.Status{Text: "", Tone: form.ToneNone}
		}

		return nil, false
	}
}

// Land takes in the outcome of the dialog's add or save.
//
// Parameters:
//   - msg: the message.
//
// Returns:
//   - tea.Cmd: nil, since the dialog starts nothing as a call ends.
//   - bool: whether the dialog closed, because its add or save succeeded.
//   - bool: whether the message was the dialog's.
//
//nolint:nonamedreturns // Same-type returns need names.
func (d *stationDialog) Land(msg tea.Msg) (cmd tea.Cmd, closed, ok bool) {
	current, mine := dialog.Claim(d, d.gen, msg)
	if !current {
		return nil, false, mine
	}

	var err error

	switch msg := msg.(type) {
	case stationAddedMsg:
		err = msg.err
	case stationSavedMsg:
		err = msg.err
	default:
		return nil, false, mine
	}

	d.busy = false

	if err == nil {
		return nil, true, true
	}

	d.status = status.Failed(err)

	return nil, false, true
}

// Paste puts pasted text into the field in focus.
//
// Parameters:
//   - text: the text.
//
// Returns:
//   - tea.Cmd: nil.
func (d *stationDialog) Paste(text string) tea.Cmd {
	field := d.field()
	if field != nil {
		field.Insert(text)
	}

	return nil
}

// Release drops nothing, since the dialog holds no secret.
func (d *stationDialog) Release() {}

// buttons returns the dialog's buttons in focus order: Cancel and Add station, or Remove, Cancel
// and Save in the Edit station dialog.
//
// Returns:
//   - []stationButton: the buttons.
func (d *stationDialog) buttons() []stationButton {
	if d.editor != nil {
		return []stationButton{stationRemove, stationCancel, stationConfirm}
	}

	return []stationButton{stationCancel, stationConfirm}
}

// field returns the field in focus.
//
// Returns:
//   - *form.Input: the field, or nil while a button has focus.
func (d *stationDialog) field() *form.Input {
	switch d.focus.At {
	case stationNameControl:
		return &d.name
	case stationURLControl:
		return &d.url
	case stationGenreControl:
		return &d.genre
	case stationCountryControl:
		return &d.country
	default:
		return nil
	}
}

// press presses the control in focus: enter in the Name field moves on to the Stream URL, enter
// in a later field and the primary button add or save the station, Cancel closes the dialog, and
// Remove asks to remove the station.
//
// Returns:
//   - tea.Cmd: the call the control starts, or nil.
//   - bool: whether the dialog closed.
func (d *stationDialog) press() (tea.Cmd, bool) {
	if d.focus.At == stationNameControl {
		d.focus.Next()

		return nil, false
	}

	if d.field() != nil {
		return d.submit(), false
	}

	switch d.buttons()[d.focus.At-stationFields] {
	case stationConfirm:
		return d.submit(), false
	case stationCancel:
		return nil, true
	case stationRemove:
		station := d.station

		return func() tea.Msg { return stationRemoveAskMsg{station: station} }, false
	default:
		return nil, false
	}
}
