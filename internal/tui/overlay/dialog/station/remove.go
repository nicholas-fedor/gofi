// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package station

import (
	"context"

	tea "charm.land/bubbletea/v2"

	"github.com/nicholas-fedor/gofi/internal/tui/components/box"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/canvas"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/keymap"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/layout"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/style"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/theme"
	"github.com/nicholas-fedor/gofi/internal/tui/overlay/dialog"
)

// removeDialog asks before a station is removed. It is drawn as the Sources view's remove dialog
// is, with the station's name in its title, its stream URL, and Cancel beside Remove.
//
// A removeDialog holds no lock, so only the update loop may use it.
type removeDialog struct {
	// deps removes the station.
	deps keepers
	// station is the station to remove.
	station listedStation
}

// Controls of the remove dialog, in the order its clicks and its [dialog.ControlZone] tags count.
const (
	// removeCancelControl is the Cancel button.
	removeCancelControl = iota
	// removeConfirmControl is the Remove button.
	removeConfirmControl
)

// newRemove returns the dialog that asks before a station is removed.
//
// Parameters:
//   - deps: the remover that removes the station, and how its call runs.
//   - station: the station.
//
// Returns:
//   - *removeDialog: the dialog.
func newRemove(deps keepers, station *listedStation) *removeDialog {
	return &removeDialog{deps: deps, station: *station}
}

// Draw draws the dialog in the middle of the area, with the station's name in its title, its stream
// URL, and Cancel beside Remove. Clicks on the buttons go to the dialog as clicks on an open
// dialog's controls do.
//
// Parameters:
//   - cv: the canvas to draw on.
//   - area: what the dialog shows over.
//   - pal: the styles to draw with.
func (d *removeDialog) Draw(cv *canvas.Canvas, area *layout.Rect, pal *style.Palette) {
	box.DrawConfirm(cv, area, &box.Confirm{
		CancelTag: dialog.ControlZone{Index: removeCancelControl},
		ActionTag: dialog.ControlZone{Index: removeConfirmControl},
		Title:     box.RemoveCopy + " " + d.station.Name,
		Action:    box.RemoveCopy,
		Lines:     []style.Segment{{Style: pal.Style(theme.TextMuted, theme.Surface, false), Text: d.station.URL}},
	}, pal)
}

// Key handles a key press as the Sources view's remove dialog does. y or enter removes the station,
// and n or esc closes the dialog. Every other key waits for the dialog.
//
// Parameters:
//   - key: the key press.
//   - text: the text the key types, which the dialog ignores.
//
// Returns:
//   - tea.Cmd: the removal, or nil.
//   - bool: whether the dialog closed.
func (d *removeDialog) Key(key, _ string) (tea.Cmd, bool) {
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
func (d *removeDialog) Land(tea.Msg) (cmd tea.Cmd, closed, ok bool) {
	return nil, false, false
}

// Paste ignores pasted text, since the dialog has no field.
//
// Parameters:
//   - text: the text.
//
// Returns:
//   - tea.Cmd: nil.
func (d *removeDialog) Paste(string) tea.Cmd {
	return nil
}

// Release drops nothing, since the dialog has no secret.
func (d *removeDialog) Release() {}

// remove starts removing the station, outside the update loop.
//
// Returns:
//   - tea.Cmd: the removal, which delivers its outcome.
func (d *removeDialog) remove() tea.Cmd {
	stations, name := d.deps.Remover, d.station.Name

	return d.deps.Run(func(ctx context.Context) tea.Msg {
		return removedMsg{Err: stations.RemoveStation(ctx, name), Name: name}
	})
}
