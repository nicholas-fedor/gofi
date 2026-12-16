// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package welcome

import (
	"slices"

	tea "charm.land/bubbletea/v2"

	"github.com/nicholas-fedor/gofi/internal/accounts"
	"github.com/nicholas-fedor/gofi/internal/tui/components/form"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/ask"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/keymap"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/theme"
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
//   - bool: whether the dialog closed.
func (d *firstRun) Key(key, text string) (tea.Cmd, bool) {
	switch {
	case key == keymap.Esc:
		return d.skip(), true
	case key == keymap.Enter:
		return d.press()
	case d.focus.Move(key):
		return nil, false
	default:
		return d.edit(key, text), false
	}
}

// Paste puts pasted text into the folder in focus, and counts the folders again.
//
// Parameters:
//   - text: the text.
//
// Returns:
//   - tea.Cmd: the pause before the count, or nil while no folder has focus.
func (d *firstRun) Paste(text string) tea.Cmd {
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
func (d *firstRun) edit(key, text string) tea.Cmd {
	if d.focused() == themeControl && (key == keymap.Left || key == keymap.Right) {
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
//   - a server button sends the TUI an ask to open its dialog over this one.
//   - Skip and Start close the dialog.
//
// Returns:
//   - tea.Cmd: the command the press starts, or nil.
//   - bool: whether the dialog closed.
func (d *firstRun) press() (tea.Cmd, bool) {
	control := d.focused()

	if cmd, ok := serverAsk(control); ok {
		return cmd, false
	}

	switch control {
	case folderControl:
		d.focus.Next()
	case addFolderControl:
		d.folders = append(d.folders, form.NewInput(""))
		d.focus = form.Focus{At: len(d.folders) - 1, Count: len(d.controls())}
	case themeControl:
		d.cycleTheme(keymap.Right)
	case autoControl, darkControl, lightControl:
		d.repaint(theme.Pick{Name: d.pick.Name, Mode: d.appearanceOf(control)})
	case skipControl:
		return d.skip(), true
	case startControl:
		return d.start(), true
	default:
		// The server buttons are handled above.
	}

	return nil, false
}

// serverAsk returns the ask for the dialog a server button of the first run opens over it: Add
// Jellyfin, Add Navidrome / Subsonic, Link Plex or Add station.
//
// Parameters:
//   - control: the control.
//
// Returns:
//   - tea.Cmd: the ask, or nil for a control that is no server button.
//   - bool: whether the control is a server button.
func serverAsk(control control) (tea.Cmd, bool) {
	switch control {
	case jellyfinControl:
		return ask.Ask(ask.AddSourceMsg{Kind: accounts.KindJellyfin}), true
	case navidromeControl:
		return ask.Ask(ask.AddSourceMsg{Kind: accounts.KindSubsonic}), true
	case plexControl:
		return ask.Ask(ask.AddSourceMsg{Kind: accounts.KindPlex}), true
	case radioControl:
		return ask.Ask(ask.AddStationMsg{}), true
	default:
		return nil, false
	}
}

// appearanceOf returns the ui.appearance value an appearance control picks.
//
// Parameters:
//   - control: Auto, Dark or Light.
//
// Returns:
//   - string: the value, or the picked one for a control the appearance row does not hold.
func (d *firstRun) appearanceOf(control control) string {
	at := int(control - autoControl)
	if at < 0 || at >= len(d.appearances) {
		return d.pick.Mode
	}

	return d.appearances[at].mode
}

// cycleTheme picks the theme family after the picked one for right, or the one before for left.
// It goes round the list of families and paints the screen with the family picked.
//
// Parameters:
//   - key: the arrow.
func (d *firstRun) cycleTheme(key string) {
	families := theme.Families()
	at := slices.IndexFunc(families, func(family theme.Family) bool { return family.ID == d.pick.Name })

	if chosen, ok := d.deps.Resolve(d.pick); ok && at < 0 {
		family, found := theme.FamilyOf(chosen.ID)

		at = slices.IndexFunc(families, func(each theme.Family) bool { return found && each.ID == family.ID })
	}

	step := 1
	if key == keymap.Left {
		step = -1
	}

	at = ((max(at, 0)+step)%len(families) + len(families)) % len(families)
	d.repaint(theme.Pick{Name: families[at].ID, Mode: d.pick.Mode})
}

// repaint picks a theme and paints the screen with it at once, as the Settings view previews.
//
// Parameters:
//   - pick: the theme and appearance.
func (d *firstRun) repaint(pick theme.Pick) {
	d.pick = pick
	d.deps.Apply(pick.Name, pick.Mode)
}
