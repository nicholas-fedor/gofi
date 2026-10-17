// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package tui

import (
	"context"

	tea "charm.land/bubbletea/v2"

	"github.com/nicholas-fedor/gofi/internal/ui/theme"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/canvas"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/keymap"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/layout"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/style"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/widget/dialog"
)

// stationRemoveDialog asks before a station is removed, drawn as the Sources view's remove
// dialog is: the station's name in its title, its stream URL, and Cancel beside Remove.
//
// A stationRemoveDialog holds no lock, so only the update loop may use it.
type stationRemoveDialog struct {
	// editor removes the station.
	editor StationEditor
	// run turns work into a command that runs outside the update loop.
	run runFunc
	// station is the station to remove.
	station radioStation
}

// stationRemovedMsg delivers the outcome of removing a station. The Radio view lists the
// stations again whether it succeeded or not.
type stationRemovedMsg struct {
	// err is the failure, or nil.
	err error
	// name is the station's name.
	name string
}

// Controls of the remove dialog, as its clicks name them.
const (
	// removeCancelControl is the Cancel button.
	removeCancelControl = iota
	// removeConfirmControl is the Remove button.
	removeConfirmControl
)

// toastRemoveTitle reports a station that could not be removed.
const toastRemoveTitle = "Could not remove station"

// The remove dialog shows as the flow dialogs do.
var _ dialog.Dialog = (*stationRemoveDialog)(nil)

// newStationRemoveDialog returns the dialog that asks before a station is removed.
//
// Parameters:
//   - editor: removes the station.
//   - run: turns work into a command that runs outside the update loop.
//   - station: the station.
//
// Returns:
//   - *stationRemoveDialog: the dialog.
func newStationRemoveDialog(editor StationEditor, run runFunc, station *radioStation) *stationRemoveDialog {
	return &stationRemoveDialog{editor: editor, run: run, station: *station}
}

// Click presses Cancel or Remove.
//
// Parameters:
//   - at: removeCancelControl or removeConfirmControl.
//
// Returns:
//   - tea.Cmd: the removal, or nil.
//   - bool: whether the dialog closed, which a press of either button closes.
func (d *stationRemoveDialog) Click(at int) (tea.Cmd, bool) {
	switch at {
	case removeConfirmControl:
		return d.remove(), true
	case removeCancelControl:
		return nil, true
	default:
		return nil, false
	}
}

// Draw draws the dialog in the middle of area. Its buttons take clicks.
//
// Parameters:
//   - cv: the canvas to draw on.
//   - area: what the dialog shows over.
//   - pal: the styles to draw with.
func (d *stationRemoveDialog) Draw(cv *canvas.Canvas, area *layout.Rect, pal *style.Palette) {
	before := len(cv.Zones())

	dialog.DrawConfirm(cv, area, &dialog.Confirm{
		CancelTag: dialogButtonZone{confirm: false}, ActionTag: dialogButtonZone{confirm: true},
		Title:  removeCopy + " " + d.station.name,
		Action: removeCopy,
		Lines:  []style.Segment{{Style: pal.Style(theme.TextMuted, theme.Surface, false), Text: d.station.url}},
	}, pal)

	// The buttons reach this dialog as the flow dialogs' controls do.
	for _, zone := range cv.Zones()[before:] {
		pressed, ok := zone.Tag.(dialogButtonZone)
		if !ok {
			continue
		}

		at := removeCancelControl
		if pressed.confirm {
			at = removeConfirmControl
		}

		cv.Mark(zone.Col, zone.Row, zone.Width, zone.Height, dialog.ControlZone{Index: at})
	}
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
func (d *stationRemoveDialog) Key(key, _ string) (tea.Cmd, bool) {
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
func (d *stationRemoveDialog) Land(tea.Msg) (cmd tea.Cmd, closed, ok bool) {
	return nil, false, false
}

// Paste ignores pasted text, since the dialog has no field.
//
// Parameters:
//   - text: the text.
//
// Returns:
//   - tea.Cmd: nil.
func (d *stationRemoveDialog) Paste(string) tea.Cmd {
	return nil
}

// Release drops nothing, since the dialog holds no secret.
func (d *stationRemoveDialog) Release() {}

// remove starts removing the station, outside the update loop.
//
// Returns:
//   - tea.Cmd: the removal, which delivers a stationRemovedMsg.
func (d *stationRemoveDialog) remove() tea.Cmd {
	editor, name := d.editor, d.station.name

	return d.run(func(ctx context.Context) tea.Msg {
		return stationRemovedMsg{err: editor.RemoveStation(ctx, name), name: name}
	})
}
