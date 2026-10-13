// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package tui

import tea "charm.land/bubbletea/v2"

// outcome is the outcome of one of a dialog's calls, which names the dialog and the call.
type outcome interface {
	// call returns the dialog that asked and the call's number in it.
	call() (any, uint64)
}

// The outcomes of the dialogs' calls.
var (
	_ outcome = serverAddedMsg{}
	_ outcome = stationAddedMsg{}
	_ outcome = subsonicTestedMsg{}
	_ outcome = jellyfinStartedMsg{}
	_ outcome = plexStartedMsg{}
	_ outcome = plexApprovedMsg{}
	_ outcome = plexTickMsg{}
	_ outcome = themeTickMsg{}
	_ outcome = themeReadMsg{}
	_ outcome = themeKeptMsg{}
	_ outcome = themeSavedMsg{}
	_ outcome = youtubeStartedMsg{}
	_ outcome = youtubeTickMsg{}
	_ outcome = youtubeAddedMsg{}
)

// claim reports how a dialog takes a message: as the outcome of the call it waits for, as an
// outcome of its own that it no longer waits for and drops, or as no outcome of its own. Every
// outcome names the dialog that asked and the call's number in it.
//
// Parameters:
//   - dialog: the dialog.
//   - gen: the number of the call the dialog waits for.
//   - msg: the message.
//
// Returns:
//   - current: whether the message is the outcome of the call the dialog waits for.
//   - mine: whether the message is an outcome of one of the dialog's calls.
//
//nolint:nonamedreturns // Same-type returns need names.
func claim(dialog any, gen uint64, msg tea.Msg) (current, mine bool) {
	owner, of := outcomeOf(msg)

	mine = owner != nil && owner == dialog

	return mine && of == gen, mine
}

// outcomeOf returns the dialog a call's outcome is for and the call's number in it.
//
// Parameters:
//   - msg: the message.
//
// Returns:
//   - any: the dialog, or nil for a message that is no dialog's outcome.
//   - uint64: the call's number.
func outcomeOf(msg tea.Msg) (any, uint64) {
	result, ok := msg.(outcome)
	if !ok {
		return nil, 0
	}

	return result.call()
}

// call returns the dialog that asked for an add or a sign-in, and the call's number.
//
// Returns:
//   - any: the dialog.
//   - uint64: the call's number.
func (m serverAddedMsg) call() (any, uint64) {
	return m.owner, m.gen
}

// call returns the dialog that asked for an add of a station, and the call's number.
//
// Returns:
//   - any: the dialog.
//   - uint64: the call's number.
func (m stationAddedMsg) call() (any, uint64) {
	return m.owner, m.gen
}

// call returns the dialog that asked for a test of a Subsonic login, and the call's number.
//
// Returns:
//   - any: the dialog.
//   - uint64: the call's number.
func (m subsonicTestedMsg) call() (any, uint64) {
	return m.owner, m.gen
}

// call returns the dialog that asked for a start of Quick Connect, and the call's number.
//
// Returns:
//   - any: the dialog.
//   - uint64: the call's number.
func (m jellyfinStartedMsg) call() (any, uint64) {
	return m.owner, m.gen
}

// call returns the dialog that asked for a start of a plex.tv sign-in, and the call's number.
//
// Returns:
//   - any: the dialog.
//   - uint64: the call's number.
func (m plexStartedMsg) call() (any, uint64) {
	return m.owner, m.gen
}

// call returns the dialog that asked for a wait for a plex.tv approval, and the call's number.
//
// Returns:
//   - any: the dialog.
//   - uint64: the call's number.
func (m plexApprovedMsg) call() (any, uint64) {
	return m.owner, m.gen
}

// call returns the dialog that asked for a tick of the Link Plex countdown, and the call's number.
//
// Returns:
//   - any: the dialog.
//   - uint64: the call's number.
func (m plexTickMsg) call() (any, uint64) {
	return m.owner, m.gen
}

// call returns the dialog that asked for the pause after the theme file changed, and the call's number.
//
// Returns:
//   - any: the dialog.
//   - uint64: the call's number.
func (m themeTickMsg) call() (any, uint64) {
	return m.owner, m.gen
}

// call returns the dialog that asked for a read of a theme file, and the call's number.
//
// Returns:
//   - any: the dialog.
//   - uint64: the call's number.
func (m themeReadMsg) call() (any, uint64) {
	return m.owner, m.gen
}

// call returns the dialog that asked for a keep of an imported theme, and the call's number.
//
// Returns:
//   - any: the dialog.
//   - uint64: the call's number.
func (m themeKeptMsg) call() (any, uint64) {
	return m.owner, m.gen
}

// call returns the dialog that asked for a start of a Google sign-in, and the call's number.
//
// Returns:
//   - any: the dialog.
//   - uint64: the call's number.
func (m youtubeStartedMsg) call() (any, uint64) {
	return m.owner, m.gen
}

// call returns the dialog that asked for a tick of the Google code's countdown, and the call's
// number.
//
// Returns:
//   - any: the dialog.
//   - uint64: the call's number.
func (m youtubeTickMsg) call() (any, uint64) {
	return m.owner, m.gen
}

// call returns the dialog that asked for an add of a YouTube source or a sign-in to its Google
// account, and the call's number.
//
// Returns:
//   - any: the dialog.
//   - uint64: the call's number.
func (m youtubeAddedMsg) call() (any, uint64) {
	return m.owner, m.gen
}
