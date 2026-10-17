// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package settings

import (
	tea "charm.land/bubbletea/v2"
)

// Action names what a section asks of the caller, beyond a change of a setting.
type Action int

// ActionMsg asks the caller to do what a section's button or row stands for.
type ActionMsg struct {
	// Arg is the folder or the service the action is for, or "".
	Arg string
	// Act is the action.
	Act Action
}

// ImportAskMsg asks the caller for the Import theme dialog.
type ImportAskMsg struct{}

// NewThemeAskMsg asks the caller for the theme editor with a copy of the theme under the
// cursor, which [State.Current] returns.
type NewThemeAskMsg struct{}

// EditThemeAskMsg asks the caller for the theme editor on the theme under the cursor, which
// [State.Current] returns.
type EditThemeAskMsg struct{}

// What a section asks of the caller.
const (
	// ActionOpenSources opens the Sources view.
	ActionOpenSources Action = iota + 1
	// ActionWelcome shows the first run again.
	ActionWelcome
	// ActionAddFolder opens the Add folder dialog.
	ActionAddFolder
	// ActionRemoveFolder asks before a music folder is removed.
	ActionRemoveFolder
	// ActionRescan scans the music folders.
	ActionRescan
	// ActionLink opens a scrobbling service's link dialog.
	ActionLink
	// ActionUnlink asks before a scrobbling service is unlinked.
	ActionUnlink
)

// Keys of the Appearance section that ask for a dialog.
const (
	// importKey asks for the Import theme dialog, as i imports stations on the Radio view.
	importKey = "i"
	// newThemeKey asks for the theme editor with a copy of the theme under the cursor, as n makes
	// a new station on the Radio view. It shadows next track there.
	newThemeKey = "n"
	// editThemeKey asks for the theme editor on the theme under the cursor, as e edits a station.
	editThemeKey = "e"
)

// action returns the command that asks the caller for an action.
//
// Parameters:
//   - act: the action.
//   - arg: the folder or the service the action is for, or "".
//
// Returns:
//   - tea.Cmd: the command, which delivers an [ActionMsg].
func action(act Action, arg string) tea.Cmd {
	return func() tea.Msg { return ActionMsg{Arg: arg, Act: act} }
}

// themeAsk returns the command that asks the caller for a dialog of the Appearance section's
// keys: i for the Import theme dialog, n for the theme editor with a copy of the theme under the
// cursor, and e for the theme editor on it.
//
// Parameters:
//   - key: the key press.
//
// Returns:
//   - tea.Cmd: the command, which delivers the ask.
//   - bool: whether the key asks for a dialog.
func themeAsk(key string) (tea.Cmd, bool) {
	switch key {
	case importKey:
		return func() tea.Msg { return ImportAskMsg{} }, true
	case newThemeKey:
		return func() tea.Msg { return NewThemeAskMsg{} }, true
	case editThemeKey:
		return func() tea.Msg { return EditThemeAskMsg{} }, true
	default:
		return nil, false
	}
}
