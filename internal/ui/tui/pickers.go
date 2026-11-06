// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package tui

import (
	"github.com/nicholas-fedor/gofi/internal/ui/tui/widget/menu"
)

// bar returns the TUI's source and sort menus as the bar of pickers they draw as, for the tabs
// whose pickers the TUI keeps: Artists, Albums and Playlists.
//
// Returns:
//   - *menu.Bar: the bar, showing the menu that is open.
func (vw *view) bar() *menu.Bar {
	var bar menu.Bar

	if vw.menu.open {
		bar.Open(menu.Sources, vw.menu.cursor)
	}

	return &bar
}
