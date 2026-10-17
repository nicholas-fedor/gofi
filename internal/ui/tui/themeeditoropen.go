// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package tui

import (
	"fmt"

	tea "charm.land/bubbletea/v2"

	"github.com/nicholas-fedor/gofi/internal/ui/theme"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/layout"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/toast"
)

// newThemeMsg asks the model for the theme editor with a copy of the theme under the Settings
// view's cursor.
type newThemeMsg struct{}

// editThemeMsg asks the model for the theme editor on the theme under the Settings view's
// cursor.
type editThemeMsg struct{}

// themeNewZone is the Settings view's New theme… button.
type themeNewZone struct{}

// Keys of the Settings view's Appearance section that open the theme editor, and the copy of the
// toast of a window too small for it, from the theme toasts legend.
const (
	// themeNewKey opens the editor with a copy of the theme under the cursor, as n makes a new
	// station on the Radio view. It shadows next track there.
	themeNewKey = "n"
	// themeEditKey opens the editor on the theme under the cursor, as e edits a station.
	themeEditKey = "e"
	// editorTooSmallTitle says how large a window the editor needs, as in Theme editor needs
	// 120×28.
	editorTooSmallTitle = "Theme editor needs %d×%d"
	// windowSizeBody says how large the window is, as in This window is 80×24.
	windowSizeBody = "This window is %d×%d"
)

// The New theme… button takes clicks.
var _ clicker = themeNewZone{}

// click opens the theme editor with a copy of the theme under the cursor.
//
// Parameters:
//   - model: the model.
//
// Returns:
//   - tea.Cmd: the toast of a window too small for the editor, or nil.
func (themeNewZone) click(model *Model) tea.Cmd {
	return model.openNewTheme()
}

// openNewTheme opens the theme editor with a copy of the theme under the Settings view's cursor.
//
// Returns:
//   - tea.Cmd: the toast of a window too small for the editor, or nil.
func (m *Model) openNewTheme() tea.Cmd {
	return m.openEditor(func(*theme.Theme) bool { return false })
}

// openEditTheme opens the theme editor on the theme under the Settings view's cursor: on the
// theme itself when the user saved it, so a save writes over its file, and on a copy of a
// built-in theme, which gofi never writes over.
//
// Returns:
//   - tea.Cmd: the toast of a window too small for the editor, or nil.
func (m *Model) openEditTheme() tea.Cmd {
	return m.openEditor(func(th *theme.Theme) bool { return !theme.IsBuiltin(th.ID) })
}

// openEditor opens the theme editor on the theme under the Settings view's cursor, unless the
// Settings view is closed or the model has nothing to keep themes with. A window smaller than
// the full layout cannot show the editor, so a warning toast says how large it must be.
//
// Parameters:
//   - inPlace: reports whether the editor changes the theme itself rather than a copy.
//
// Returns:
//   - tea.Cmd: the toast's timer, or nil.
func (m *Model) openEditor(inPlace func(th *theme.Theme) bool) tea.Cmd {
	if m.view.settings == nil || m.opts.ThemeFiles == nil {
		return nil
	}

	if layout.For(m.width, m.height) != layout.Full {
		title := fmt.Sprintf(editorTooSmallTitle, layout.FullMinWidth, layout.FullMinHeight)

		return m.view.toasts.Push(toast.Warning, title, fmt.Sprintf(windowSizeBody, m.width, m.height))
	}

	chosen, ok := m.view.settings.current()
	if !ok {
		return nil
	}

	m.openDialog(newThemeEditor(&editorSeed{
		keeper: m.opts.ThemeFiles, run: m.run, paint: m.repaint, from: chosen.theme, themes: m.opts.Themes,
		replace: inPlace(chosen.theme),
	}))
	m.repaint()

	return nil
}
