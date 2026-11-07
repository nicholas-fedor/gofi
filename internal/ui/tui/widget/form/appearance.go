// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package form

import "github.com/nicholas-fedor/gofi/internal/ui/tui/foundations/theme"

// AppearanceCopy labels the Auto, Dark and Light choice of the Settings view, the first run and
// the theme editor.
const AppearanceCopy = "Appearance"

// AppearanceLabel returns how an appearance choice names a ui.appearance value.
//
// Parameters:
//   - mode: the ui.appearance value, such as [theme.ModeDark].
//
// Returns:
//   - string: Auto, Dark or Light.
func AppearanceLabel(mode string) string {
	switch mode {
	case theme.ModeDark:
		return "Dark"
	case theme.ModeLight:
		return "Light"
	default:
		return "Auto"
	}
}
