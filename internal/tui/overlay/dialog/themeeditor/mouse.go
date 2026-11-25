// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package themeeditor

import (
	tea "charm.land/bubbletea/v2"

	"github.com/nicholas-fedor/gofi/internal/tui/overlay/dialog"
)

// Click presses a button of Discard changes. Discard changes is the one dialog of the editor's
// own that marks its buttons as a flow dialog's.
//
// Parameters:
//   - at: the button's place in the confirm's focus order.
//
// Returns:
//   - tea.Cmd: nil.
//   - bool: whether the editor closed, because Discard was pressed.
func (d *Dialog) Click(at int) (tea.Cmd, bool) {
	if d.confirm == nil {
		return nil, false
	}

	cmd, closed := d.confirm.Click(at)
	if !closed {
		return cmd, false
	}

	return cmd, d.closeConfirm()
}

// ClickTag takes a click on a control of the editor, which focuses the control and presses it, as
// [Dialog.Press] does.
//
// Parameters:
//   - tag: the tag of the zone the click hit.
//
// Returns:
//   - cmd: the command the press starts, or nil.
//   - closed: whether the editor closed.
//   - ok: whether the zone is a control of the editor.
//
//nolint:nonamedreturns // Same-type returns need names.
func (d *Dialog) ClickTag(tag any) (cmd tea.Cmd, closed, ok bool) {
	zone, ok := tag.(dialog.EditorZone)
	if !ok {
		return nil, false, false
	}

	cmd, closed = d.Press(zone.Control, zone.Item)

	return cmd, closed, true
}

// Press focuses a control of the editor and presses it, as a click does:
//   - a token of the list moves the cursor to it.
//   - an appearance is chosen.
//   - a stepper's arrow steps it.
//   - Cancel and Save act.
//
// While Discard changes shows, the editor's own controls take no clicks.
//
// Parameters:
//   - control: the control's place in the focus order.
//   - item: the token, the appearance or the arrow, as [dialog.EditorZone] names it.
//
// Returns:
//   - tea.Cmd: the command the press starts, or nil.
//   - bool: whether the editor closed.
func (d *Dialog) Press(control, item int) (tea.Cmd, bool) {
	if d.confirm != nil || control < 0 || control >= Controls {
		return nil, false
	}

	d.focusOn(control)

	switch control {
	case ListControl:
		d.moveCursor(item)
	case ModeControl:
		d.choose(item)
	case RedControl, GreenControl, BlueControl:
		d.nudge(control-RedControl, item)
	case CancelControl:
		return d.cancel()
	case SaveControl:
		return d.save(), false
	default:
		// A click on a field only focuses it.
	}

	return nil, false
}
