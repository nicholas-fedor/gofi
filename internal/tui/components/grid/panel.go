// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package grid

import (
	"github.com/nicholas-fedor/gofi/internal/catalog"
	"github.com/nicholas-fedor/gofi/internal/tui/components/list"
	"github.com/nicholas-fedor/gofi/internal/tui/components/paging"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/layout"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/style"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/theme"
)

// Head is what the top border of a panel that lists album rows shows beside its count. It holds
// the title and the room the count keeps. It also holds the pickers the caller draws and which
// of the List and Grid buttons is active.
type Head struct {
	// Title is the panel's title, such as Albums.
	Title string
	// Menus are the source and sort pickers, as the caller draws them in the top border, with the
	// sort picker last.
	Menus []style.Segment
	// CountCells is how many cells the title reserves for the count, which fixes the toolbar's
	// place.
	CountCells int
	// Grid reports whether the grid shows, which makes the Grid button the active one.
	Grid bool
}

// The List and Grid buttons and the rule of a panel that lists album rows, from the design
// boards.
const (
	// listIcon is the icon of the button that shows the list.
	listIcon = "≡"
	// gridIcon is the icon of the button that shows the grid.
	gridIcon = "▦"
	// narrowDashes is the shortest rule between the count and the toolbar of a narrow panel.
	narrowDashes = 2
	// wideDashes is the shortest rule between the count and the toolbar of a wide panel.
	wideDashes = 1
)

// Panel describes the borders of a panel that lists album rows, the Albums panel or the Playlists
// panel. The top border has the title with the count of the rows and the pickers the caller
// gives. It also has the List and Grid buttons, with the one that shows active. The bottom
// border has the range of the rows that show. A wide panel brings the toolbar a cell closer to
// the count.
//
// Parameters:
//   - head: the title, the room the count keeps, the pickers and the button that is active.
//   - rows: the listing.
//   - width: the width of the panel, including its border.
//   - first: the first visible row, from zero.
//   - visible: how many rows fit.
//   - pal: the styles to draw with.
//
// Returns:
//   - style.Panel: the panel's title, count, toolbar, menus and footer.
func Panel(
	head *Head, rows *list.List[catalog.Album], width, first, visible int, pal *style.Palette,
) style.Panel {
	length, _ := rows.Length()
	count := rows.Count()

	dashes := narrowDashes
	if layout.Wide(width) {
		dashes = wideDashes
	}

	active, idle := pal.Style(theme.AccentFg, theme.Accent, true), pal.Style(theme.TextMuted, theme.SurfaceAlt, false)
	listTab, gridTab := active, idle

	if head.Grid {
		listTab, gridTab = idle, active
	}

	return style.Panel{
		Title:  head.Title,
		Count:  count,
		Picked: "",
		Footer: paging.RangeText(first, visible, length, count),
		Toolbar: []style.Segment{
			{Style: listTab, Text: " " + listIcon + " List "},
			{Style: gridTab, Text: " " + gridIcon + " Grid "},
		},
		Menus:      head.Menus,
		Background: theme.Background,
		CountCells: head.CountCells,
		Dashes:     dashes,
		Focused:    true,
	}
}
