// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package tui

import (
	"slices"

	"github.com/nicholas-fedor/gofi/internal/ui/theme"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/canvas"
)

// Albums panel borders, from the 80x24 and 120x36 design boards.
const (
	// sourcePrefix names the source picker in wide panels.
	sourcePrefix = "source "
	// sortPrefix names the sort picker in wide panels.
	sortPrefix = "sort "
	// narrowDashes is the shortest rule between the count and the toolbar of a narrow panel.
	narrowDashes = 2
	// wideDashes is the shortest rule between the count and the toolbar of a wide panel.
	wideDashes = 1
)

// albumsPanel describes the Albums panel borders. The source picker takes the accent color while
// the source menu is open, and the separator after it the pickers' muted color. The sort picker
// names the order of the listing: recently added for every album, and year for one artist's
// albums. A wide panel names both pickers and brings the toolbar a cell closer to the count.
//
// Parameters:
//   - vw: the TUI state, which holds the albums and the name of their source.
//   - width: the width of the panel, including its border.
//   - first: the first visible row, from zero.
//   - visible: how many rows fit.
//   - pal: the styles to draw with.
//
// Returns:
//   - panelSpec: the panel's title, count, toolbar, menus and footer.
func albumsPanel(vw *view, width, first, visible int, pal *palette) panelSpec {
	picker := pal.style(theme.TextMuted, theme.Background, false)
	label := pal.style(theme.TextDim, theme.Background, false)

	order := sortLabel
	if vw.artist.set() {
		order = yearLabel
	}

	length, _ := vw.albums.length()
	count := countText(vw.albums)

	menus := []segment{
		sourcePicker(vw.source, &vw.menu, pal),
		{style: picker, text: separator},
		{style: picker, text: order + menuArrow},
	}
	dashes := narrowDashes

	if wide(width) {
		menus = slices.Insert(menus, len(menus)-1, segment{style: label, text: sortPrefix})
		menus = slices.Insert(menus, 0, segment{style: label, text: sourcePrefix})
		dashes = wideDashes
	}

	return panelSpec{
		title:  tabAlbums.title(),
		count:  count,
		footer: rangeText(first, visible, length, count),
		toolbar: []segment{
			{style: pal.style(theme.AccentFg, theme.Accent, true), text: " " + listIcon + " List "},
			{style: pal.style(theme.TextMuted, theme.SurfaceAlt, false), text: " " + gridIcon + " Grid "},
		},
		menus:      menus,
		background: theme.Background,
		countCells: albumCountCells,
		dashes:     dashes,
		focused:    true,
	}
}

// sourcePicker returns the source picker of a panel's top border: the name of the source the
// panel lists and the menu arrow, in the accent color while the source menu is open.
//
// Parameters:
//   - name: the display name of the source.
//   - menu: the source menu.
//   - pal: the styles to draw with.
//
// Returns:
//   - segment: the picker.
func sourcePicker(name string, menu *sourceMenu, pal *palette) segment {
	style := pal.style(theme.TextMuted, theme.Background, false)
	if menu.open {
		style = pal.style(theme.Accent, theme.Background, false)
	}

	return segment{style: style, text: name + menuArrow}
}

// sourcePickerCol returns the column of the source picker's text in the top border of the
// Albums, Artists or Tracks panel, past its name in a wide panel, which the source menu's names
// line up under.
//
// Parameters:
//   - area: the panel area.
//   - spec: the panel's borders, whose menus start with the source picker.
//
// Returns:
//   - int: the column.
func sourcePickerCol(area *rect, spec *panelSpec) int {
	col := menusCol(area, spec.menus)
	if wide(area.width) {
		col += canvas.Width(sourcePrefix)
	}

	return col
}

// wide reports whether a panel is wide enough for the track count column and the picker names,
// as the main panel of the full layout always is.
//
// Parameters:
//   - width: the width of the panel, including its border.
//
// Returns:
//   - bool: whether the panel is at least as wide as the full layout's narrowest main panel.
func wide(width int) bool {
	return width >= fullMinWidth-sidebarWidth
}
