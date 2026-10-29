// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package themeeditor

import tea "charm.land/bubbletea/v2"

// Zone is a control of the theme editor, such as a field, the appearance choice or a token of
// the list. A stepper's arrow and a button are zones too. A click on it goes to [Dialog.Press].
type Zone struct {
	// Control is the control's place in the editor's focus order.
	Control int
	// Item is the token's place in design order for the list, or the appearance's place in the
	// choice. It is -1 or 1 for a stepper's arrows, and 0 for any other control.
	Item int
}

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
//   - item: the token, the appearance or the arrow, as [Zone] names it.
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
