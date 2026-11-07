// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package station

import (
	"context"

	tea "charm.land/bubbletea/v2"

	"github.com/nicholas-fedor/gofi/internal/tui/foundations/keymap"
)

// RemoveDialog asks before a station is removed. It is drawn as the Sources view's remove dialog
// is: the station's name in its title, its stream URL, and Cancel beside Remove.
//
// A RemoveDialog holds no lock, so only the update loop may use it.
type RemoveDialog struct {
	// deps removes the station.
	deps Deps
	// station is the station to remove.
	station Station
}

// Controls of the remove dialog, which [RemoveDialog.Click] and the dialog's
// [dialog.ControlZone] tags count in.
const (
	// RemoveCancelControl is the Cancel button.
	RemoveCancelControl = iota
	// RemoveConfirmControl is the Remove button.
	RemoveConfirmControl
)

// NewRemove returns the dialog that asks before a station is removed.
//
// Parameters:
//   - deps: the remover that removes the station, and how its call runs.
//   - station: the station.
//
// Returns:
//   - *RemoveDialog: the dialog.
func NewRemove(deps Deps, station *Station) *RemoveDialog {
	return &RemoveDialog{deps: deps, station: *station}
}

// Key handles a key press as the Sources view's remove dialog does: y or enter removes the
// station, and n or esc closes the dialog. Every other key waits for the dialog.
//
// Parameters:
//   - key: the key press.
//   - text: the text the key types, which the dialog ignores.
//
// Returns:
//   - tea.Cmd: the removal, or nil.
//   - bool: whether the dialog closed.
func (d *RemoveDialog) Key(key, _ string) (tea.Cmd, bool) {
	switch key {
	case keymap.Confirm, keymap.Enter:
		return d.remove(), true
	case keymap.Cancel, keymap.Esc:
		return nil, true
	default:
		return nil, false
	}
}

// Land takes in no outcome, since the dialog closes as its removal starts.
//
// Parameters:
//   - msg: the message.
//
// Returns:
//   - tea.Cmd: nil.
//   - bool: false.
//   - bool: false, since no message is the dialog's.
//
//nolint:nonamedreturns // Same-type returns need names.
func (d *RemoveDialog) Land(tea.Msg) (cmd tea.Cmd, closed, ok bool) {
	return nil, false, false
}

// Paste ignores pasted text, since the dialog has no field.
//
// Parameters:
//   - text: the text.
//
// Returns:
//   - tea.Cmd: nil.
func (d *RemoveDialog) Paste(string) tea.Cmd {
	return nil
}

// Release drops nothing, since the dialog holds no secret.
func (d *RemoveDialog) Release() {}

// Station returns the station to remove.
//
// Returns:
//   - Station: the station.
func (d *RemoveDialog) Station() Station {
	return d.station
}

// remove starts removing the station, outside the update loop.
//
// Returns:
//   - tea.Cmd: the removal, which delivers a [RemovedMsg].
func (d *RemoveDialog) remove() tea.Cmd {
	remover, name := d.deps.Remover, d.station.Name

	return d.deps.Run(func(ctx context.Context) tea.Msg {
		return RemovedMsg{Err: remover.RemoveStation(ctx, name), Name: name}
	})
}
