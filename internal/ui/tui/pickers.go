// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package tui

import (
	"github.com/nicholas-fedor/gofi/internal/ui/tui/canvas"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/layout"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/style"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/widget/menu"
)

// bar returns the TUI's source and sort menus as the bar of pickers they draw as, for the tabs
// whose pickers the TUI keeps: Artists, Albums and Playlists.
//
// Returns:
//   - *menu.Bar: the bar, showing the menu that is open.
func (vw *view) bar() *menu.Bar {
	var bar menu.Bar

	switch {
	case vw.menu.open:
		bar.Open(menu.Sources, vw.menu.cursor)
	case vw.sort.open:
		bar.Open(menu.Sorts, vw.sort.cursor)
	default:
		// No menu is open.
	}

	return &bar
}

// drawListMenus draws the open source or sort menu of the Albums or the Playlists panel under its
// picker, from the panel as drawn.
//
// Parameters:
//   - cv: the canvas to draw on.
//   - area: the panel area.
//   - spec: what the panel's borders show, with its pickers.
//   - names: the sort menu's entries.
//   - vw: the TUI state, which holds the menus.
//   - pal: the styles to draw with.
func drawListMenus(
	cv *canvas.Canvas, area *layout.Rect, spec *style.Panel, names []string, vw *view, pal *style.Palette,
) {
	switch {
	case vw.menu.open:
		drawSourceMenu(cv, area, menu.SourceCol(area, spec.Menus), &vw.menu, pal)
	case vw.sort.open:
		drawSortMenu(cv, area, menu.SortCol(area, spec.Menus), names, &vw.sort, pal)
	default:
		// No menu is open.
	}
}
