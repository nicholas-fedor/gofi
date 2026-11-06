// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package tui

import (
	"github.com/nicholas-fedor/gofi/internal/ui/caption"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/canvas"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/layout"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/sourcecard"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/style"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/widget/menu"
)

// drawSourceMenu draws the open source menu over the top of a panel, under its source picker,
// as [menu.Draw] places it, with each source's status mark and its count or status word.
//
// Parameters:
//   - cv: the canvas to draw on.
//   - panel: the panel the menu hangs in, including its border.
//   - picker: the column of the source picker in the panel's top border.
//   - sources: the menu, with its entries and cursor.
//   - pal: the styles to draw with.
func drawSourceMenu(cv *canvas.Canvas, panel *layout.Rect, picker int, sources *sourceMenu, pal *style.Palette) {
	rows := make([]menu.Row, 0, len(sources.entries))
	for i := range sources.entries {
		entry := &sources.entries[i]

		rows = append(rows, sourcecard.MenuRow(entry.Name, entry.Status, entry.Count, entry.Counted, pal))
	}

	geometry := menu.Layout{
		BoxTag: menuBoxZone{}, ItemTag: menuItem,
		Rows: rows, Cursor: sources.cursor, Inset: menu.MarkInset, Chrome: menu.MarkChrome, End: 0,
		LabelCells: menu.CountCells, Rule: 0,
	}

	menu.Draw(cv, panel, picker, &geometry, pal)
}

// drawSortMenu draws the open sort menu over the top of a panel, under its sort picker, as
// [menu.Draw] places it. It names each order the listing offers, with no mark and no label, and
// Favorites only below a rule while gofi keeps favorites.
//
// Parameters:
//   - cv: the canvas to draw on.
//   - panel: the panel the menu hangs in, including its border.
//   - picker: the column of the sort picker in the panel's top border.
//   - names: the menu's entries, in order, Favorites only last when the menu offers it.
//   - sorts: the menu, with its cursor.
//   - pal: the styles to draw with.
func drawSortMenu(
	cv *canvas.Canvas, panel *layout.Rect, picker int, names []string, sorts *sortMenu, pal *style.Palette,
) {
	rows := menu.SortRows(names, pal)

	rule := 0
	if len(names) > 1 && names[len(names)-1] == caption.FavoritesOnly {
		rule = len(names) - 1
	}

	geometry := menu.Layout{
		BoxTag: menuBoxZone{}, ItemTag: menuItem,
		Rows: rows, Cursor: sorts.cursor, Inset: menu.PlainInset, Chrome: menu.PlainChrome, End: 0, LabelCells: 0,
		Rule: rule,
	}

	menu.Draw(cv, panel, picker, &geometry, pal)
}
