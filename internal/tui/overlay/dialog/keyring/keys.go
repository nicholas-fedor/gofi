// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package keyring

import (
	tea "charm.land/bubbletea/v2"

	"github.com/nicholas-fedor/gofi/internal/tui/foundations/ask"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/keymap"
)

// Key handles a key press:
//   - the focus keys pick a choice as the focus moves onto it.
//   - enter presses the control in focus.
//   - esc skips the flow.
//
// Parameters:
//   - key: the key press.
//
// Returns:
//   - tea.Cmd: the command the key starts, or nil.
//   - bool: whether the dialog closed.
func (d *noKeyring[F]) Key(key, _ string) (tea.Cmd, bool) {
	switch {
	case key == keymap.Esc:
		return nil, true
	case key == keymap.Enter:
		return d.press()
	case d.focus.Move(key):
		if d.focus.At < choices {
			d.choice = d.focus.At
		}

		return nil, false
	default:
		return nil, false
	}
}

// Paste ignores pasted text, since the dialog has no field.
//
// Returns:
//   - tea.Cmd: nil.
func (d *noKeyring[F]) Paste(string) tea.Cmd { return nil }

// press presses the control in focus. The "gofi doctor" button has the TUI copy the command that
// checks the keyring. A choice or Continue closes the dialog and has the TUI carry out the choice.
//
// Returns:
//   - tea.Cmd: the ask to copy, or the command that delivers the choice for the TUI to carry out.
//   - bool: whether the dialog closed.
func (d *noKeyring[F]) press() (tea.Cmd, bool) {
	if d.focus.At == doctorControl {
		return ask.Ask(ask.CopyMsg{Text: doctorCopy}), false
	}

	flow, choice := d.flow, d.choice

	return func() tea.Msg { return pickedMsg[F]{Flow: flow, Choice: choice} }, true
}
