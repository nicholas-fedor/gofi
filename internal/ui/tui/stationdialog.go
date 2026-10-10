// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package tui

import (
	"context"

	tea "charm.land/bubbletea/v2"

	"github.com/nicholas-fedor/gofi/internal/ui/tui/canvas"
)

// stationDialog is the Add station dialog the first run's Radio button opens: the station's
// name and stream address, drawn as the Add Navidrome / Subsonic dialog is.
//
// A stationDialog holds no lock, so only the update loop may use it. Its call runs outside the
// loop and hands its outcome back as a message for land.
type stationDialog struct {
	// setup adds the station.
	setup LibrarySetup
	// run turns work into a command that runs outside the update loop.
	run runFunc
	// status is the status line.
	status flowStatus
	// name is the station's name.
	name textField
	// url is the stream address.
	url textField
	// focus is the control in focus.
	focus focusRing
	// gen numbers the adds, so the outcome of one the dialog no longer waits for is dropped.
	gen uint64
	// adding reports whether an add is in flight.
	adding bool
}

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

// Controls of the Add station dialog, in focus order.
const (
	// stationNameControl is the Name field.
	stationNameControl = iota
	// stationURLControl is the Stream URL field.
	stationURLControl
	// stationCancelControl is the Cancel button.
	stationCancelControl
	// stationAddControl is the Add station button.
	stationAddControl
	// stationControls is how many controls take focus.
	stationControls
)

// Copy of the Add station dialog.
const (
	// addStationCopy is the dialog's title and the button that adds the station.
	addStationCopy = "Add station"
	// stationNameCopy labels the station's name.
	stationNameCopy = "Name"
	// streamURLCopy labels the stream address.
	streamURLCopy = "Stream URL"
	// addingCopy is the status line while the station is added.
	addingCopy = "Adding…"
	// stationFields is how many fields the dialog asks for.
	stationFields = 2
)

// newStationDialog returns the dialog with empty fields and the focus on the name.
//
// Parameters:
//   - setup: adds the station.
//   - run: turns work into a command that runs outside the update loop.
//
// Returns:
//   - *stationDialog: the dialog.
func newStationDialog(setup LibrarySetup, run runFunc) *stationDialog {
	return &stationDialog{
		setup: setup, run: run, status: flowStatus{text: "", tone: toneNone}, name: newTextField(""),
		url: newTextField(""), focus: focusRing{at: stationNameControl, count: stationControls}, gen: 0,
		adding: false,
	}
}

// add starts adding the station, unless an add is in flight or a field is empty.
//
// Returns:
//   - tea.Cmd: the add, which delivers a stationAddedMsg, or nil.
func (d *stationDialog) add() tea.Cmd {
	for _, each := range []struct {
		field *textField
		what  string
	}{{&d.name, "station name"}, {&d.url, "stream URL"}} {
		if each.field.empty() {
			d.status = flowStatus{text: missingCopy + each.what, tone: toneFailed}

			return nil
		}
	}

	if d.adding {
		return nil
	}

	d.adding, d.gen = true, d.gen+1
	d.status = flowStatus{text: addingCopy, tone: toneBusy}

	setup, gen, name, rawURL := d.setup, d.gen, d.name.text(), d.url.text()

	return d.run(func(ctx context.Context) tea.Msg {
		return stationAddedMsg{err: setup.AddStation(ctx, name, rawURL), owner: d, gen: gen}
	})
}

// click focuses the control at a place in the focus order, and presses it when it is a button,
// as enter does.
//
// Parameters:
//   - at: the control's place in the focus order.
//
// Returns:
//   - tea.Cmd: the add, or nil.
//   - bool: whether the dialog closed.
func (d *stationDialog) click(at int) (tea.Cmd, bool) {
	if at < 0 || at >= stationControls {
		return nil, false
	}

	d.focus.at = at
	if d.field() != nil {
		return nil, false
	}

	return d.press()
}

// draw draws the dialog in the middle of area: the Name and Stream URL fields, the status line,
// and Cancel and Add station at the right. A click on a field or its label focuses it, and a
// click on a button presses it.
//
// Parameters:
//   - cv: the canvas to draw on.
//   - area: what the dialog shows over.
//   - pal: the styles to draw with.
func (d *stationDialog) draw(cv *canvas.Canvas, area *rect, pal *palette) {
	box := drawFlowDialog(cv, area, addStationCopy, subsonicWidth, formHeight(stationFields), pal)
	at := d.focus.at

	drawForm(cv, &box, []formField{
		{
			tag: formZone{index: stationNameControl}, field: &d.name, label: stationNameCopy,
			focused: at == stationNameControl,
		},
		{
			tag: formZone{index: stationURLControl}, field: &d.url, label: streamURLCopy,
			focused: at == stationURLControl,
		},
	}, &d.status, nil, []button{
		{
			tag: formZone{index: stationCancelControl}, label: cancelCopy, kind: buttonPlain,
			focused: at == stationCancelControl,
		},
		{
			tag: formZone{index: stationAddControl}, label: addStationCopy, kind: buttonPrimary,
			focused: at == stationAddControl,
		},
	}, pal)
}

// field returns the field in focus.
//
// Returns:
//   - *textField: the field, or nil while a button has focus.
func (d *stationDialog) field() *textField {
	switch d.focus.at {
	case stationNameControl:
		return &d.name
	case stationURLControl:
		return &d.url
	default:
		return nil
	}
}

// gaps returns the dialog's blank rows in the order a short area leaves them out.
//
// Returns:
//   - []int: the rows, as formGaps gives them.
func (d *stationDialog) gaps() []int {
	return formGaps(stationFields)
}

// key handles a key press as the Add Navidrome / Subsonic dialog does: the focus keys, enter
// on the control in focus, with the Stream URL field's enter adding the station, and esc to
// close.
//
// Parameters:
//   - key: the key press.
//   - text: the text the key types, or "".
//
// Returns:
//   - tea.Cmd: the add, or nil.
//   - bool: whether the dialog closed.
func (d *stationDialog) key(key, text string) (tea.Cmd, bool) {
	switch {
	case key == escKey:
		return nil, true
	case key == enterKey:
		return d.press()
	case d.focus.move(key):
		return nil, false
	default:
		field := d.field()
		if field != nil && !field.cursorKey(key) && field.edit(key, text) {
			d.status = flowStatus{text: "", tone: toneNone}
		}

		return nil, false
	}
}

// land takes in the outcome of the dialog's add.
//
// Parameters:
//   - msg: the message.
//
// Returns:
//   - tea.Cmd: nil, since the dialog starts nothing as a call ends.
//   - bool: whether the dialog closed, because its add succeeded.
//   - bool: whether the message was the dialog's.
//
//nolint:nonamedreturns // Same-type returns need names.
func (d *stationDialog) land(msg tea.Msg) (cmd tea.Cmd, closed, ok bool) {
	current, mine := claim(d, d.gen, msg)

	added, ok := msg.(stationAddedMsg)
	if !current || !ok {
		return nil, false, mine
	}

	d.adding = false

	if added.err == nil {
		return nil, true, true
	}

	d.status = failedStatus(added.err)

	return nil, false, true
}

// paste puts pasted text into the field in focus.
//
// Parameters:
//   - text: the text.
//
// Returns:
//   - tea.Cmd: nil.
func (d *stationDialog) paste(text string) tea.Cmd {
	field := d.field()
	if field != nil {
		field.insert(text)
	}

	return nil
}

// press presses the control in focus: enter in the Name field moves to the Stream URL, whose
// enter adds the station, as Add station does, and Cancel closes the dialog.
//
// Returns:
//   - tea.Cmd: the add, or nil.
//   - bool: whether the dialog closed.
func (d *stationDialog) press() (tea.Cmd, bool) {
	switch d.focus.at {
	case stationNameControl:
		d.focus.next()
	case stationURLControl, stationAddControl:
		return d.add(), false
	case stationCancelControl:
		return nil, true
	default:
		// Every control is listed above.
	}

	return nil, false
}

// release drops nothing, since the dialog holds no secret.
func (d *stationDialog) release() {}
