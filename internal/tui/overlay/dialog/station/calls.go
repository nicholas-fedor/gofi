// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package station

import (
	"context"

	tea "charm.land/bubbletea/v2"

	"github.com/nicholas-fedor/gofi/internal/library/stations"
	"github.com/nicholas-fedor/gofi/internal/signin"
	"github.com/nicholas-fedor/gofi/internal/tui/overlay/dialog/account"
	"github.com/nicholas-fedor/gofi/internal/tui/overlay/dialog/account/kind"
)

// addedMsg delivers the outcome of adding a station. A station that was added shows in the Radio
// view whether its dialog still shows or not.
type addedMsg struct {
	// Err is the failure, or nil.
	Err error
	// Owner is the dialog that asked, which alone takes the outcome.
	Owner any
	// Gen is the number of the add in its dialog.
	Gen uint64
}

// savedMsg delivers the outcome of saving a station the Edit station dialog changed. A station
// that was saved shows in the Radio view whether its dialog still shows or not.
type savedMsg struct {
	// Err is the failure, or nil.
	Err error
	// Owner is the dialog that asked, which alone takes the outcome.
	Owner any
	// Gen is the save's number in its dialog.
	Gen uint64
}

// removeAskMsg asks for the dialog that confirms the removal of a station, which the Edit
// station dialog's Remove button opens in its place.
type removeAskMsg struct {
	// station is the station to remove.
	station listedStation
}

// removedMsg delivers the outcome of removing a station. The Radio view lists the stations again
// whether it succeeded or not.
type removedMsg struct {
	// Err is the failure, or nil.
	Err error
	// Name is the station's name.
	Name string
}

// The outcomes of an add and of a save end the call of the dialog that asked.
var (
	_ account.Ended = addedMsg{}
	_ account.Ended = savedMsg{}
)

// added returns what the Add station dialog's calls reach. The adder adds the station entered in
// the fields, with its genre, its country and its logo as the details known of it.
//
// Parameters:
//   - adder: adds the station.
//
// Returns:
//   - *kind.Target: the target, whose add delivers the outcome of the add.
func added(adder adder) *kind.Target {
	return &kind.Target{
		Done: nil,
		Submit: func(ctx context.Context, call kind.Call, in *signin.Inputs) tea.Msg {
			details := stations.Details{
				Genre: in.Text[fieldGenre], Country: in.Text[fieldCountry], Codec: "", Homepage: "",
				Logo: in.Text[fieldLogo], UUID: "", Kbps: 0, Variable: false,
			}

			_, err := adder.AddStation(ctx, in.Text[fieldName], in.Text[fieldURL], details)

			return addedMsg{Err: err, Owner: call.Owner, Gen: call.Gen}
		},
		Begin: nil, Finish: nil, Remove: nil, Methods: rules(),
	}
}

// edited returns what the Edit station dialog's calls reach. The editor changes the station under
// its old name to what is entered in the fields. Its Remove delivers the ask for the remove dialog
// of the station as the dialog opened on it.
//
// Parameters:
//   - editor: saves the station.
//   - station: the station, as the dialog opens on it.
//
// Returns:
//   - *kind.Target: the target, whose save delivers the saved station.
func edited(editor editor, station *listedStation) *kind.Target {
	was := *station

	return &kind.Target{
		Done: nil,
		Submit: func(ctx context.Context, call kind.Call, in *signin.Inputs) tea.Msg {
			change := stations.Change{
				Name: in.Text[fieldName], URL: in.Text[fieldURL], Genre: in.Text[fieldGenre],
				Country: in.Text[fieldCountry], Logo: in.Text[fieldLogo],
			}

			_, err := editor.UpdateStation(ctx, was.Name, change)

			return savedMsg{Err: err, Owner: call.Owner, Gen: call.Gen}
		},
		Begin: nil, Finish: nil, Methods: rules(),
		Remove: func() tea.Msg { return removeAskMsg{station: was} },
	}
}

// rules returns the rules of a station's one way to be added or saved. A station needs its name
// and its stream URL, and goes without its genre, its country and its logo. None of its fields is
// secret.
//
// Returns:
//   - []signin.Method: the rules.
func rules() []signin.Method {
	return []signin.Method{{
		Name: kindName, Label: "", Page: "", Redirect: "",
		Fields: []signin.Field{
			{Name: fieldName, Label: "", Secret: false, Optional: false, EditRequired: false, Kept: false},
			{Name: fieldURL, Label: "", Secret: false, Optional: false, EditRequired: false, Kept: false},
			{Name: fieldGenre, Label: "", Secret: false, Optional: true, EditRequired: false, Kept: false},
			{Name: fieldCountry, Label: "", Secret: false, Optional: true, EditRequired: false, Kept: false},
			{Name: fieldLogo, Label: "", Secret: false, Optional: true, EditRequired: false, Kept: false},
		},
	}}
}

// Call returns the dialog that asked for an add of a station, and the call's number.
//
// Returns:
//   - any: the dialog.
//   - uint64: the call's number.
func (m addedMsg) Call() (any, uint64) {
	return m.Owner, m.Gen
}

// Call returns the dialog that asked for a save of a station, and the call's number.
//
// Returns:
//   - any: the dialog.
//   - uint64: the call's number.
func (m savedMsg) Call() (any, uint64) {
	return m.Owner, m.Gen
}

// End returns the failure of the add, since an add links no account.
//
// Returns:
//   - string: always "".
//   - error: the failure, or nil.
func (m addedMsg) End() (string, error) {
	return "", m.Err
}

// End returns the save's failure, since a save links no account.
//
// Returns:
//   - string: always "".
//   - error: the failure, or nil.
func (m savedMsg) End() (string, error) {
	return "", m.Err
}
