// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package tui

import (
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/style"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/theme"
	themeeditordialog "github.com/nicholas-fedor/gofi/internal/tui/overlay/dialog/themeeditor"
)

// repaint picks the theme for the setting and appearance. While the theme editor is open, the
// screen paints in the theme it edits instead.
func (m *Model) repaint() {
	if editor, ok := m.view.dialog.(*themeeditordialog.Dialog); ok {
		m.palette = style.New(editor.Draft())

		return
	}

	appearance := m.detected

	switch m.opts.Appearance {
	case theme.ModeDark:
		appearance = theme.Dark
	case theme.ModeLight:
		appearance = theme.Light
	default:
		// Auto follows the detected terminal appearance.
	}

	chosen, err := theme.Resolve(m.opts.Themes, m.opts.Theme, appearance)
	if err != nil {
		m.log.Warn().Err(err).Msg("using the gofi theme")

		chosen, err = theme.Resolve(m.opts.Themes, theme.FallbackFamily, appearance)
		if err != nil {
			return
		}
	}

	m.palette = style.New(chosen)
}
