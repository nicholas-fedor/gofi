// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package tui

import (
	"slices"

	tea "charm.land/bubbletea/v2"

	themeeditordialog "github.com/nicholas-fedor/gofi/internal/ui/tui/dialog/themeeditor"
	themeimportdialog "github.com/nicholas-fedor/gofi/internal/ui/tui/dialog/themeimport"
	settingsview "github.com/nicholas-fedor/gofi/internal/ui/tui/view/settings"
)

// themeImportZone is the Settings view's Import… button.
type themeImportZone struct{}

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

// landThemeKept takes in a theme the Import theme dialog kept. The theme joins the themes the model
// paints with. The Settings view lists it and paints with it. The view keeps it as the theme in
// use.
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

	cmd := m.view.settings.Add(msg.Kept)
	m.view.settings.Resize(panelHeight(m.height))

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
	case settingsview.ImportAskMsg:
		m.openThemeImport()

		return nil, true
	case themeimportdialog.KeptMsg:
		return m.landThemeKept(&msg), true
	case settingsview.ExportedMsg:
		return m.landThemeExported(&msg), true
	case settingsview.NewThemeAskMsg:
		return m.openNewTheme(), true
	case settingsview.EditThemeAskMsg:
		return m.openEditTheme(), true
	case themeeditordialog.SavedMsg:
		return m.landThemeSaved(&msg), true
	default:
		return nil, false
	}
}
