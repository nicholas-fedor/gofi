// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package tui

import (
	"github.com/nicholas-fedor/gofi/internal/ui/theme"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/style"
)

// repaint picks the theme for the setting and appearance. While the theme editor is open, the
// screen paints in the theme it edits instead.
func (m *Model) repaint() {
	if editor, ok := m.view.dialog.(*themeEditor); ok {
		m.palette = style.New(editor.draft)

		return
	}

	appearance := m.detected

	switch m.opts.Appearance {
	case appearanceDark:
		appearance = theme.Dark
	case appearanceLight:
		appearance = theme.Light
	default:
		// Auto follows the detected terminal appearance.
	}

	chosen, err := theme.Resolve(m.opts.Themes, m.opts.Theme, appearance)
	if err != nil {
		m.log.Warn().Err(err).Msg("using the gofi theme")

		chosen, err = theme.Resolve(m.opts.Themes, fallbackTheme, appearance)
		if err != nil {
			return
		}
	}

	m.palette = style.New(chosen)
}
