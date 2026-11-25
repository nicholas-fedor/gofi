// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package tui

import (
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/layout"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/theme"
	panelview "github.com/nicholas-fedor/gofi/internal/tui/panel/view"
	"github.com/nicholas-fedor/gofi/internal/tui/screen/themes"
)

// newThemes returns the themes the model paints with, over the themes, the pick and the keepers
// of its options. They reach the theme editor, the Settings view and the first run through the
// model's fields as each call runs, so the model may build those after them.
//
// Returns:
//   - *themes.Themes: the themes, which paint nothing until they repaint.
func (m *Model) newThemes() *themes.Themes {
	return themes.New(&themes.Deps{
		Log: &m.log, Run: m.run, Files: m.opts.ThemeFiles, Store: m.opts.Settings, Toasts: &m.view.toasts,
		Draft:    func() (*theme.Theme, bool) { return m.view.dialogs.Draft() },
		Settings: func() panelview.Settings { return m.view.panel.Cover().Settings() },
		Beneath:  func() bool { return m.view.dialogs.BeneathOpen() },
		Area:     func() layout.Rect { return layout.MainPanel(m.width, m.height) },
		Themes:   m.opts.Themes, Name: m.opts.Theme, Mode: m.opts.Appearance,
	})
}
