// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package stationimport

import (
	"github.com/nicholas-fedor/gofi/internal/library/stations"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/widget/dialog"
)

// readMsg delivers the stations of the playlist the Import dialog read, or why it could
// not be read.
type readMsg struct {
	// err is the failure, or nil.
	err error
	// owner is the dialog that asked, which alone takes the outcome.
	owner any
	// entries are the playlist's stations.
	entries []stations.Entry
	// gen is the read's number.
	gen uint64
}

// ImportedMsg delivers the outcome of the Import dialog's import. The stations added
// show in the Radio view whether the dialog still shows or not.
type ImportedMsg struct {
	// Err is the failure, or nil.
	Err error
	// Owner is the dialog that asked, which alone takes the outcome.
	Owner any
	// Tally counts the stations added and left out.
	Tally stations.Tally
	// Gen is the import's number in its dialog.
	Gen uint64
}

// The outcomes of the Import dialog's calls name the dialog that asked.
var (
	_ dialog.Outcome = readMsg{}
	_ dialog.Outcome = ImportedMsg{}
)

// Call returns the dialog that asked for an import of stations, and the call's number.
//
// Returns:
//   - any: the dialog.
//   - uint64: the call's number.
func (m ImportedMsg) Call() (any, uint64) {
	return m.Owner, m.Gen
}

// Call returns the dialog that asked for a read of a playlist, and the call's number.
//
// Returns:
//   - any: the dialog.
//   - uint64: the call's number.
func (m readMsg) Call() (any, uint64) {
	return m.owner, m.gen
}
