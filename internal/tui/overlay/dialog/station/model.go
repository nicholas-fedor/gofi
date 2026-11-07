// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package station

import (
	"context"

	tea "charm.land/bubbletea/v2"

	"github.com/nicholas-fedor/gofi/internal/library/stations"
	"github.com/nicholas-fedor/gofi/internal/tui/components/box"
	"github.com/nicholas-fedor/gofi/internal/tui/components/form"
	"github.com/nicholas-fedor/gofi/internal/tui/overlay/dialog"
	"github.com/nicholas-fedor/gofi/internal/tui/overlay/dialog/status"
)

// Adder adds the stations the Add station dialog asks for: the first run's setup or the Radio
// view's editor. Its calls run outside the update loop.
type Adder interface {
	// AddStation adds a station with the details known of it.
	AddStation(ctx context.Context, name, rawURL string, details stations.Details) (stations.Station, error)
}

// Editor saves the stations the Edit station dialog changes. Its calls run outside the update
// loop.
type Editor interface {
	// UpdateStation changes the name, the stream URL, the genre and the country of the station
	// with name.
	UpdateStation(ctx context.Context, name string, change stations.Change) (stations.Station, error)
}

// Remover removes the stations the remove dialog confirms. Its calls run outside the update
// loop.
type Remover interface {
	// RemoveStation removes the station with name.
	RemoveStation(ctx context.Context, name string) error
}

// Deps is what the station dialogs call outside themselves. A dialog uses only the one it needs.
type Deps struct {
	// Adder adds the station of the Add station dialog.
	Adder Adder
	// Editor saves the station of the Edit station dialog.
	Editor Editor
	// Remover removes the station of the remove dialog.
	Remover Remover
	// Run turns work into a command that runs outside the update loop.
	Run func(fn func(ctx context.Context) tea.Msg) tea.Cmd
}

// Station is a station the dialogs edit or remove, as the Radio view lists it.
type Station struct {
	// Name is the station's name.
	Name string
	// URL is its stream address.
	URL string
	// Genre is its genre, or "".
	Genre string
	// Country is its country code, or "".
	Country string
}

// Dialog is the Add station dialog or the Edit station dialog. The Radio view's n and the first
// run's Radio button open Add station. The Radio view's e opens Edit station on the station under
// the cursor. Both hold the station's name, stream URL, genre and country, drawn as the Add
// Navidrome / Subsonic dialog is.
//
// A Dialog holds no lock, so only the update loop may use it. Its calls run outside the loop and
// hand their outcomes back as messages for Land.
type Dialog struct {
	// deps adds the station, or saves it in the Edit station dialog.
	deps Deps
	// station is the station the Edit station dialog edits, as it was when the dialog opened, or
	// the zero station in the Add station dialog.
	station Station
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
	// focus is the control in focus.
	focus form.Focus
	// gen numbers the calls, so the outcome of a call older than the last one is dropped.
	gen uint64
	// edit reports whether the dialog is the Edit station dialog.
	edit bool
	// busy reports whether an add or a save is in flight.
	busy bool
}

// button is a button of the station dialogs.
type button int

// Fields of the station dialogs in focus order. [Dialog.Click] and the dialog's
// [dialog.ControlZone] tags count in this order. The buttons follow them: Cancel and Add
// station, or Remove, Cancel and Save in the Edit station dialog.
const (
	// NameControl is the Name field.
	NameControl = iota
	// URLControl is the Stream URL field.
	URLControl
	// GenreControl is the Genre field.
	GenreControl
	// CountryControl is the Country field.
	CountryControl
	// Fields is how many fields the dialogs hold.
	Fields
)

// Buttons of the station dialogs.
const (
	// cancelButton closes the dialog.
	cancelButton button = iota + 1
	// confirmButton adds the station, or saves it.
	confirmButton
	// removeButton asks to remove the station, in the Edit station dialog.
	removeButton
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

// The dialogs are open dialogs, and the add and edit dialog names its blank rows.
var (
	_ dialog.Dialog = (*Dialog)(nil)
	_ box.GapLister = (*Dialog)(nil)
	_ dialog.Dialog = (*RemoveDialog)(nil)
)

// New returns the Add station dialog with empty fields and the focus on the name.
//
// Parameters:
//   - deps: the adder that adds the station, and how its call runs.
//
// Returns:
//   - *Dialog: the dialog.
func New(deps Deps) *Dialog {
	added := &Dialog{
		deps: deps, status: form.Status{Text: "", Tone: form.ToneNone}, name: form.NewInput(""),
		url: form.NewInput(""), genre: form.NewInput(""), country: form.NewInput(""),
		station: Station{Name: "", URL: "", Genre: "", Country: ""}, focus: form.Focus{At: NameControl, Count: 0},
		gen: 0, edit: false, busy: false,
	}

	added.focus.Count = Fields + len(added.buttons())

	return added
}

// NewEdit returns the Edit station dialog of a station, its fields filled in and the focus on
// the name.
//
// Parameters:
//   - deps: the editor that saves the station, and how its call runs.
//   - station: the station.
//
// Returns:
//   - *Dialog: the dialog.
func NewEdit(deps Deps, station *Station) *Dialog {
	edit := New(deps)

	edit.edit, edit.station = true, *station
	edit.name, edit.url = form.NewInput(station.Name), form.NewInput(station.URL)
	edit.genre, edit.country = form.NewInput(station.Genre), form.NewInput(station.Country)
	edit.focus.Count = Fields + len(edit.buttons())

	return edit
}

// Focus returns the control in focus.
//
// Returns:
//   - int: the control's place in the focus order.
func (d *Dialog) Focus() int {
	return d.focus.At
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
func (d *Dialog) Land(msg tea.Msg) (cmd tea.Cmd, closed, ok bool) {
	current, mine := dialog.Claim(d, d.gen, msg)
	if !current {
		return nil, false, mine
	}

	var err error

	switch msg := msg.(type) {
	case AddedMsg:
		err = msg.Err
	case SavedMsg:
		err = msg.Err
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

// Name returns the name in the Name field.
//
// Returns:
//   - string: the name.
func (d *Dialog) Name() string {
	return d.name.Text()
}

// Release drops nothing, since the dialog holds no secret.
func (d *Dialog) Release() {}

// Station returns the station the Edit station dialog edits, as it was when the dialog opened.
//
// Returns:
//   - Station: the station, or the zero station in the Add station dialog.
func (d *Dialog) Station() Station {
	return d.station
}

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
//   - string: Add station, or Edit station.
func (d *Dialog) Title() string {
	if d.edit {
		return editStationCopy
	}

	return addStationCopy
}

// buttons returns the dialog's buttons in focus order: Cancel and Add station, or Remove, Cancel
// and Save in the Edit station dialog.
//
// Returns:
//   - []button: the buttons.
func (d *Dialog) buttons() []button {
	if d.edit {
		return []button{removeButton, cancelButton, confirmButton}
	}

	return []button{cancelButton, confirmButton}
}
