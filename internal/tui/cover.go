// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package tui

import (
	tea "charm.land/bubbletea/v2"

	"github.com/nicholas-fedor/gofi/internal/tui/foundations/theme"
)

// applyTheme paints the TUI with a theme setting and an appearance at once, as the Settings view
// previews and keeps them.
//
// Parameters:
//   - name: the ui.theme value.
//   - mode: the ui.appearance value.
func (m *Model) applyTheme(name, mode string) {
	m.opts.Theme, m.opts.Appearance = name, mode
	m.repaint()
}

// background takes the terminal's background color, which the auto appearance follows, and
// repaints with it. The Settings view, while it shows, previews the auto appearance with it.
//
// Parameters:
//   - msg: the terminal's answer.
func (m *Model) background(msg *tea.BackgroundColorMsg) {
	m.detected = theme.Light
	if msg.IsDark() {
		m.detected = theme.Dark
	}

	if settings := m.view.panel.Cover().Settings(); settings != nil {
		settings.Appearance().Detect(m.detected)
	}

	m.repaint()
}
