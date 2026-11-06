// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package tui

import (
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
