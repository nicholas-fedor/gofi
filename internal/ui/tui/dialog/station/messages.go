// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package station

import "github.com/nicholas-fedor/gofi/internal/ui/tui/widget/dialog"

// AddedMsg delivers the outcome of adding a station. A station that was added shows in the Radio
// view whether its dialog still shows or not.
type AddedMsg struct {
	// Err is the failure, or nil.
	Err error
	// Owner is the dialog that asked, which alone takes the outcome.
	Owner any
	// Gen is the add's number in its dialog.
	Gen uint64
}

// SavedMsg delivers the outcome of saving a station the Edit station dialog changed. A station
// that was saved shows in the Radio view whether its dialog still shows or not.
type SavedMsg struct {
	// Err is the failure, or nil.
	Err error
	// Owner is the dialog that asked, which alone takes the outcome.
	Owner any
	// Gen is the save's number in its dialog.
	Gen uint64
}

// RemoveAskMsg asks for the dialog that confirms the removal of a station, which the Edit
// station dialog's Remove button opens in its place.
type RemoveAskMsg struct {
	// Station is the station to remove.
	Station Station
}

// RemovedMsg delivers the outcome of removing a station. The Radio view lists the stations again
// whether it succeeded or not.
type RemovedMsg struct {
	// Err is the failure, or nil.
	Err error
	// Name is the station's name.
	Name string
}

// The outcomes of an add and of a save name the dialog that asked.
var (
	_ dialog.Outcome = AddedMsg{}
	_ dialog.Outcome = SavedMsg{}
)

// Call returns the dialog that asked for an add of a station, and the call's number.
//
// Returns:
//   - any: the dialog.
//   - uint64: the call's number.
func (m AddedMsg) Call() (any, uint64) {
	return m.Owner, m.Gen
}

// Call returns the dialog that asked for a save of a station, and the call's number.
//
// Returns:
//   - any: the dialog.
//   - uint64: the call's number.
func (m SavedMsg) Call() (any, uint64) {
	return m.Owner, m.Gen
}
