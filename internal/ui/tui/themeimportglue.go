// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package tui

import (
	"slices"

	tea "charm.land/bubbletea/v2"

	"github.com/nicholas-fedor/gofi/internal/ui/theme"
	themeimportdialog "github.com/nicholas-fedor/gofi/internal/ui/tui/dialog/themeimport"
)

// importThemeMsg asks the model for the Import theme dialog.
type importThemeMsg struct{}

// themeImportZone is the Settings view's Import… button.
type themeImportZone struct{}

// themeImportKey opens the Import theme dialog from the Settings view, as i imports stations
// on the Radio view.
const themeImportKey = "i"

// The Import… button takes clicks.
var _ clicker = themeImportZone{}

// click opens the Import theme dialog.
//
// Parameters:
//   - model: the model.
//
// Returns:
//   - tea.Cmd: nil.
func (themeImportZone) click(model *Model) tea.Cmd {
	model.openThemeImport()

	return nil
}

// add lists a theme just imported and previews it, then keeps it, as enter keeps a theme.
//
// Parameters:
//   - th: the theme.
//
// Returns:
//   - tea.Cmd: the command that keeps the pick, or nil.
func (s *settingsState) add(th *theme.Theme) tea.Cmd {
	s.choices = append(s.choices, themeChoice{theme: th, mode: th.Appearance.String()})
	s.resolver.themes = append(slices.Clone(s.resolver.themes), th)
	s.pick = s.resolver.pickFor(th, s.chosen)

	s.follow()
	s.apply(s.pick.name, s.pick.mode)

	return s.keep()
}

// landThemeKept takes in a theme the Import theme dialog kept: the theme joins the themes the
// model paints with, and the Settings view lists it, paints with it and keeps it as the theme
// in use.
//
// Parameters:
//   - msg: the outcome.
//
// Returns:
//   - tea.Cmd: the command that keeps the pick, or nil when the theme was not kept.
func (m *Model) landThemeKept(msg *themeimportdialog.KeptMsg) tea.Cmd {
	if msg.Err != nil {
		m.log.Warn().Err(msg.Err).Msg("could not keep the imported theme")

		return nil
	}

	m.opts.Themes = append(slices.Clone(m.opts.Themes), msg.Kept)

	if m.view.settings == nil {
		m.applyTheme(msg.Kept.ID, m.opts.Appearance)

		return nil
	}

	cmd := m.view.settings.add(msg.Kept)
	m.view.settings.resize(panelHeight(m.height))

	return cmd
}

// openThemeImport opens the Import theme dialog over the screen, unless the model has nothing to
// import themes with.
func (m *Model) openThemeImport() {
	if m.opts.ThemeFiles == nil {
		return
	}

	m.openDialog(themeimportdialog.New(themeimportdialog.Deps{Keeper: m.opts.ThemeFiles, Run: m.run},
		slices.Clone(m.opts.Themes)))
}

// themeOutcome takes in the messages of the Import theme flow, of the export and of the theme
// editor that change the model whatever shows: the dialog or the editor asked for, the theme
// kept, the theme exported, and the theme the editor saved.
//
// Parameters:
//   - msg: the message.
//
// Returns:
//   - tea.Cmd: the command the outcome starts, or nil.
//   - bool: whether the message was one of them.
func (m *Model) themeOutcome(msg tea.Msg) (tea.Cmd, bool) {
	switch msg := msg.(type) {
	case importThemeMsg:
		m.openThemeImport()

		return nil, true
	case themeimportdialog.KeptMsg:
		return m.landThemeKept(&msg), true
	case themeExportedMsg:
		return m.landThemeExported(&msg), true
	case newThemeMsg:
		return m.openNewTheme(), true
	case editThemeMsg:
		return m.openEditTheme(), true
	case themeSavedMsg:
		return m.landThemeSaved(&msg), true
	default:
		return nil, false
	}
}
