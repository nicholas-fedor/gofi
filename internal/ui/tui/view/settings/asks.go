// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package settings

import (
	tea "charm.land/bubbletea/v2"

	"github.com/nicholas-fedor/gofi/internal/ui/theme"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/keymap"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/view"
)

// Action names what a section asks of the caller, beyond a change of a setting.
type Action int

// ActionMsg asks the caller to do what a section's button or row stands for.
type ActionMsg struct {
	// Act is the action.
	Act Action
}

// What a section asks of the caller.
const (
	// ActionOpenSources opens the Sources view.
	ActionOpenSources Action = iota + 1
	// ActionWelcome shows the first run again.
	ActionWelcome
	// ActionRescan scans the music folders.
	ActionRescan
)

// action returns the command that asks the caller for an action.
//
// Parameters:
//   - act: the action.
//
// Returns:
//   - tea.Cmd: the command, which delivers an [ActionMsg].
func action(act Action) tea.Cmd {
	return func() tea.Msg { return ActionMsg{Act: act} }
}

// themeAsk returns the command that asks the caller for a dialog of the Appearance section's
// keys: i for the Import theme dialog, n for the theme editor with a copy of the theme under the
// cursor, and e for the theme editor on it. The editor changes a theme the user saved itself, and
// a built-in theme only as a copy.
//
// Parameters:
//   - key: the key press.
//
// Returns:
//   - tea.Cmd: the command, which delivers the ask.
//   - bool: whether the key asks for a dialog.
func (s *State) themeAsk(key string) (tea.Cmd, bool) {
	switch key {
	case keymap.Import:
		return view.Ask(view.ImportThemeMsg{}), true
	case keymap.New:
		return s.editAsk(false), true
	case keymap.Edit:
		return s.editAsk(true), true
	default:
		return nil, false
	}
}

// editAsk returns the command that asks for the theme editor on the theme under the cursor.
//
// Parameters:
//   - own: whether the editor changes the theme itself where the user saved it.
//
// Returns:
//   - tea.Cmd: the ask, or nil while no theme is under the cursor.
func (s *State) editAsk(own bool) tea.Cmd {
	chosen, ok := s.Current()
	if !ok {
		return nil
	}

	return view.Ask(view.EditThemeMsg{Theme: chosen, InPlace: own && !theme.IsBuiltin(chosen.ID)})
}
