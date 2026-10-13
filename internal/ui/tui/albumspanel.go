// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package tui

import (
	"slices"
	"strings"

	"github.com/nicholas-fedor/gofi/internal/sources"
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
	// menuArrowLead is how many cells before the source picker's arrow the source menu's names
	// start: a five-letter name, such as Local, and the space before the arrow.
	menuArrowLead = 6
)

// albumsPanel describes the borders of the Albums or the Playlists panel. The source picker takes
// the accent color while the source menu is open, and the separator after it the pickers' muted
// color. The sort picker names the order in use for the listing, and takes the accent color while
// the sort menu is open. A wide panel names both pickers and brings the toolbar a cell closer to
// the count. A panel of playlists reads Playlists in its title and counts them, and its sort
// picker names the one order playlists list in, the order their source keeps them in.
//
// Parameters:
//   - vw: the TUI state, which holds the menus and the artist filter.
//   - sh: the shelf, which holds the rows and the name of their source.
//   - width: the width of the panel, including its border.
//   - first: the first visible row, from zero.
//   - visible: how many rows fit.
//   - pal: the styles to draw with.
//
// Returns:
//   - panelSpec: the panel's title, count, toolbar, menus and footer.
func albumsPanel(vw *view, sh *shelf, width, first, visible int, pal *palette) panelSpec {
	picker := pal.style(theme.TextMuted, theme.Background, false)
	label := pal.style(theme.TextDim, theme.Background, false)

	length, _ := sh.albums.length()
	count := countText(sh.albums)

	order := sortPicker(vw, pal)
	if sh.playlists {
		order = segment{style: picker, text: sortName(sources.SortAdded) + menuArrow}
	}

	// The sort picker comes last, which sortPickerCol counts on.
	menus := []segment{
		sourcePicker(sh.source, &vw.menu, pal),
		{style: picker, text: separator},
		order,
	}
	dashes := narrowDashes

	if wide(width) {
		menus = slices.Insert(menus, len(menus)-1, segment{style: label, text: sortPrefix})
		menus = slices.Insert(menus, 0, segment{style: label, text: sourcePrefix})
		dashes = wideDashes
	}

	title, countCells := tabAlbums.title(), albumCountCells
	if sh.playlists {
		title, countCells = playlistsTitle, playlistCountCells
	}

	return panelSpec{
		title:  title,
		count:  count,
		footer: rangeText(first, visible, length, count),
		toolbar: []segment{
			{style: pal.style(theme.AccentFg, theme.Accent, true), text: " " + listIcon + " List "},
			{style: pal.style(theme.TextMuted, theme.SurfaceAlt, false), text: " " + gridIcon + " Grid "},
		},
		menus:      menus,
		background: theme.Background,
		countCells: countCells,
		dashes:     dashes,
		focused:    true,
	}
}

// markAlbumsBorder marks the top border of the Albums or Playlists panel: the List and Grid
// buttons, and the source and sort pickers.
//
// Parameters:
//   - cv: the canvas to mark.
//   - area: the panel area.
//   - spec: the panel's borders, whose toolbar holds the List button and then the Grid button.
func markAlbumsBorder(cv *canvas.Canvas, area *rect, spec *panelSpec) {
	markToolbar(cv, area, spec, []any{viewToggleZone{grid: false}, viewToggleZone{grid: true}})
	markPickers(cv, area, spec)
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

// sortPicker returns the sort picker of the Albums panel's top border: the name of the order in
// use for the listing, or Favorites only, and the menu arrow, in the accent color while the sort
// menu is open.
//
// Parameters:
//   - vw: the TUI state, which holds the sort menu and the artist filter.
//   - pal: the styles to draw with.
//
// Returns:
//   - segment: the picker.
func sortPicker(vw *view, pal *palette) segment {
	style := pal.style(theme.TextMuted, theme.Background, false)
	if vw.sort.open {
		style = pal.style(theme.Accent, theme.Background, false)
	}

	name := sortName(vw.sort.inUse(vw.artist))
	if vw.sort.favoritesOnly(vw.artist) {
		name = favoritesOnlyCopy
	}

	return segment{style: style, text: name + menuArrow}
}

// drawAlbumMenus draws the menu open over the Albums panel: the source menu under the source
// picker, or the sort menu under the sort picker.
//
// Parameters:
//   - cv: the canvas to draw on.
//   - area: the panel area.
//   - spec: the panel's borders, whose menus hold both pickers.
//   - vw: the TUI state, which holds both menus.
//   - pal: the styles to draw with.
func drawAlbumMenus(cv *canvas.Canvas, area *rect, spec *panelSpec, vw *view, pal *palette) {
	switch {
	case vw.menu.open:
		drawSourceMenu(cv, area, sourcePickerCol(area, spec), &vw.menu, pal)
	case vw.sort.open:
		drawSortMenu(cv, area, sortPickerCol(area, spec), vw.sort.names(vw.artist), &vw.sort, pal)
	default:
		// No menu is open.
	}
}

// sourcePickerCol returns the column the source menu's names start at under the source picker
// of the Albums, Artists, Tracks or Playlists panel: menuArrowLead cells before the picker's
// arrow, which is the picker's text for a five-letter source such as Local. The menu hangs from
// the arrow, so it opens at one place whichever source the picker names, as the source menu
// boards of the Albums and Playlists views show.
//
// Parameters:
//   - area: the panel area.
//   - spec: the panel's borders, whose menus start with the source picker, past its name in a
//     wide panel.
//
// Returns:
//   - int: the column.
func sourcePickerCol(area *rect, spec *panelSpec) int {
	col := menusCol(area, spec.menus)

	for _, seg := range spec.menus {
		width := canvas.Width(seg.text)
		if strings.HasSuffix(seg.text, menuArrow) {
			return col + width - 1 - menuArrowLead
		}

		col += width
	}

	return col
}

// sortPickerCol returns the column of the sort picker's text in the top border of the Albums
// panel, which the sort menu's names line up under. The sort picker is the last of the menus,
// past its name in a wide panel.
//
// Parameters:
//   - area: the panel area.
//   - spec: the panel's borders, whose menus end with the sort picker.
//
// Returns:
//   - int: the column.
func sortPickerCol(area *rect, spec *panelSpec) int {
	col := menusCol(area, spec.menus)

	for _, seg := range spec.menus[:max(len(spec.menus)-1, 0)] {
		col += canvas.Width(seg.text)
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
