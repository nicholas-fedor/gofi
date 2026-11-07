// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package view

import (
	"github.com/nicholas-fedor/gofi/internal/ui/tui/foundations/theme"
)

// EditThemeMsg asks for the theme editor on a theme.
type EditThemeMsg struct {
	// Theme is the theme the editor starts from.
	Theme *theme.Theme
	// InPlace reports whether the editor changes the theme itself, so a save writes over its file,
	// rather than a copy.
	InPlace bool
}

// ImportThemeMsg asks for the Import theme dialog.
type ImportThemeMsg struct{}
