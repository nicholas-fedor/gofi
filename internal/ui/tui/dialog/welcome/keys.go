// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package welcome

import (
	tea "charm.land/bubbletea/v2"

	"github.com/nicholas-fedor/gofi/internal/ui/theme"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/keymap"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/widget/form"
)

// Key handles a key press:
//   - tab, shift+tab and the up and down arrows move the focus.
//   - enter presses the control in focus.
//   - esc skips, as Skip does.
//   - the left and right arrows pick the theme before or after on the theme picker.
//   - every other key edits the folder in focus, and a folder that changes is counted again.
//
// Parameters:
//   - key: the key press.
//   - text: the text the key types, or "".
//
// Returns:
//   - tea.Cmd: the command the key starts, or nil.
//   - Action: what the key asks of the caller.
func (d *Dialog) Key(key, text string) (tea.Cmd, Action) {
	switch {
	case key == keymap.Esc:
		return d.skip(), Closes
	case key == keymap.Enter:
		return d.press()
	case d.focus.Move(key):
		return nil, Stays
	default:
		return d.edit(key, text), Stays
	}
}

// Paste puts pasted text into the folder in focus, and counts the folders again.
//
// Parameters:
//   - text: the text.
//
// Returns:
//   - tea.Cmd: the pause before the count, or nil while no folder has focus.
func (d *Dialog) Paste(text string) tea.Cmd {
	field := d.folder()
	if field == nil {
		return nil
	}

	field.Insert(text)

	return d.recount()
}

// edit hands a key press that moves no focus to the control in focus. The left and right arrows
// pick the theme before or after on the theme picker. A folder field takes the key and counts
// the folders again when it changes.
//
// Parameters:
//   - key: the key press.
//   - text: the text the key types, or "".
//
// Returns:
//   - tea.Cmd: the pause before the count, or nil.
func (d *Dialog) edit(key, text string) tea.Cmd {
	if d.Focused() == Theme && (key == keymap.Left || key == keymap.Right) {
		d.cycleTheme(key)

		return nil
	}

	field := d.folder()
	if field != nil && !field.CursorKey(key) && field.Edit(key, text) {
		return d.recount()
	}

	return nil
}

// press presses the control in focus:
//   - enter in a folder moves to the next control.
//   - add folder adds an empty folder below the last and focuses it.
//   - the theme picker picks the next theme.
//   - an appearance picks itself.
//   - the server, Skip and Start buttons ask the caller for their dialog or to close.
//
// Returns:
//   - tea.Cmd: the command the press starts, or nil.
//   - Action: what the press asks of the caller.
func (d *Dialog) press() (tea.Cmd, Action) {
	control := d.Focused()

	action, ok := serverDialog(control)
	if ok {
		return nil, action
	}

	switch control {
	case Folder:
		d.focus.Next()
	case AddFolder:
		d.folders = append(d.folders, form.NewInput(""))
		d.focus = form.Focus{At: len(d.folders) - 1, Count: len(d.controls())}
	case Theme:
		d.cycleTheme(keymap.Right)
	case Auto, Dark, Light:
		d.repaint(theme.Pick{Name: d.pick.Name, Mode: d.appearanceOf(control)})
	case Skip:
		return d.skip(), Closes
	case Start:
		return d.start(), Closes
	default:
		// The server buttons ask for their dialogs above.
	}

	return nil, Stays
}

// serverDialog returns the dialog a server button of the first run asks the caller for.
//
// Parameters:
//   - control: the control.
//
// Returns:
//   - Action: the dialog to open, or Stays for a control that is no server button.
//   - bool: whether the control is a server button.
func serverDialog(control Control) (Action, bool) {
	switch control {
	case Jellyfin:
		return OpensJellyfin, true
	case Navidrome:
		return OpensNavidrome, true
	case Plex:
		return OpensPlex, true
	case Radio:
		return OpensStation, true
	default:
		return Stays, false
	}
}
