// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package tui

import (
	"slices"
	"strings"

	"github.com/nicholas-fedor/gofi/internal/sources"
	"github.com/nicholas-fedor/gofi/internal/ui/theme"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/canvas"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/layout"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/paging"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/style"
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
//   - style.Panel: the panel's title, count, toolbar, menus and footer.
func albumsPanel(vw *view, sh *shelf, width, first, visible int, pal *style.Palette) style.Panel {
	picker := pal.Style(theme.TextMuted, theme.Background, false)
	label := pal.Style(theme.TextDim, theme.Background, false)

	length, _ := sh.albums.Length()
	count := paging.CountText(sh.albums)

	order := sortPicker(vw, pal)
	if sh.playlists {
		order = style.Segment{Style: picker, Text: sortName(sources.SortAdded) + style.MenuArrow}
	}

	// The sort picker comes last, which sortPickerCol counts on.
	menus := []style.Segment{
		sourcePicker(sh.source, &vw.menu, pal),
		{Style: picker, Text: style.Separator},
		order,
	}
	dashes := narrowDashes

	if wide(width) {
		menus = slices.Insert(menus, len(menus)-1, style.Segment{Style: label, Text: sortPrefix})
		menus = slices.Insert(menus, 0, style.Segment{Style: label, Text: sourcePrefix})
		dashes = wideDashes
	}

	title, countCells := tabAlbums.title(), albumCountCells
	if sh.playlists {
		title, countCells = playlistsTitle, playlistCountCells
	}

	return style.Panel{
		Title:  title,
		Count:  count,
		Footer: paging.RangeText(first, visible, length, count),
		Toolbar: []style.Segment{
			{Style: pal.Style(theme.AccentFg, theme.Accent, true), Text: " " + listIcon + " List "},
			{Style: pal.Style(theme.TextMuted, theme.SurfaceAlt, false), Text: " " + gridIcon + " Grid "},
		},
		Menus:      menus,
		Background: theme.Background,
		CountCells: countCells,
		Dashes:     dashes,
		Focused:    true,
	}
}

// markAlbumsBorder marks the top border of the Albums or Playlists panel: the List and Grid
// buttons, and the source and sort pickers.
//
// Parameters:
//   - cv: the canvas to mark.
//   - area: the panel area.
//   - spec: the panel's borders, whose toolbar holds the List button and then the Grid button.
func markAlbumsBorder(cv *canvas.Canvas, area *layout.Rect, spec *style.Panel) {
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
//   - style.Segment: the picker.
func sourcePicker(name string, menu *sourceMenu, pal *style.Palette) style.Segment {
	paint := pal.Style(theme.TextMuted, theme.Background, false)
	if menu.open {
		paint = pal.Style(theme.Accent, theme.Background, false)
	}

	return style.Segment{Style: paint, Text: name + style.MenuArrow}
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
//   - style.Segment: the picker.
func sortPicker(vw *view, pal *style.Palette) style.Segment {
	paint := pal.Style(theme.TextMuted, theme.Background, false)
	if vw.sort.open {
		paint = pal.Style(theme.Accent, theme.Background, false)
	}

	name := sortName(vw.sort.inUse(vw.artist))
	if vw.sort.favoritesOnly(vw.artist) {
		name = favoritesOnlyCopy
	}

	return style.Segment{Style: paint, Text: name + style.MenuArrow}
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
func drawAlbumMenus(cv *canvas.Canvas, area *layout.Rect, spec *style.Panel, vw *view, pal *style.Palette) {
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
func sourcePickerCol(area *layout.Rect, spec *style.Panel) int {
	col := style.MenusCol(area, spec.Menus)

	for _, seg := range spec.Menus {
		width := canvas.Width(seg.Text)
		if strings.HasSuffix(seg.Text, style.MenuArrow) {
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
func sortPickerCol(area *layout.Rect, spec *style.Panel) int {
	col := style.MenusCol(area, spec.Menus)

	for _, seg := range spec.Menus[:max(len(spec.Menus)-1, 0)] {
		col += canvas.Width(seg.Text)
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
	return width >= layout.FullMinWidth-sidebarWidth
}
