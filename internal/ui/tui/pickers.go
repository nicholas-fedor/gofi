// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package tui

import (
	"slices"
	"strings"

	"github.com/nicholas-fedor/gofi/internal/ui/theme"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/canvas"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/layout"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/style"
)

// Pickers of the panels' top borders, from the 80x24 and 120x36 design boards.
const (
	// sourcePrefix names the source picker in wide panels.
	sourcePrefix = "source "
	// sortPrefix names the sort picker in wide panels.
	sortPrefix = "sort "
	// menuArrowLead is how many cells before the source picker's arrow the source menu's names
	// start: a five-letter name, such as Local, and the space before the arrow.
	menuArrowLead = 6
)

// listMenus returns the pickers in the top border of the Albums or the Playlists panel. They are
// the source picker, the separator in the pickers' muted color and the sort picker. The sort picker
// comes last, so the sort menu's names line up under the last picker. A wide panel names both
// pickers.
//
// Parameters:
//   - source: the source picker.
//   - order: the sort picker.
//   - width: the width of the panel, including its border.
//   - pal: the styles to draw with.
//
// Returns:
//   - []style.Segment: the pickers.
func listMenus(source, order style.Segment, width int, pal *style.Palette) []style.Segment {
	separator := style.Segment{Style: pal.Style(theme.TextMuted, theme.Background, false), Text: style.Separator}
	menus := []style.Segment{source, separator, order}

	if layout.Wide(width) {
		label := pal.Style(theme.TextDim, theme.Background, false)

		menus = slices.Insert(menus, len(menus)-1, style.Segment{Style: label, Text: sortPrefix})
		menus = slices.Insert(menus, 0, style.Segment{Style: label, Text: sourcePrefix})
	}

	return menus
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

// drawListMenus draws the menu open over the Albums or the Playlists panel: the source menu under
// the source picker, or the sort menu under the sort picker with the entries names gives it.
//
// Parameters:
//   - cv: the canvas to draw on.
//   - area: the panel area.
//   - spec: the panel's borders, whose menus hold both pickers.
//   - names: the entries of the sort menu.
//   - vw: the TUI state, which holds both menus.
//   - pal: the styles to draw with.
func drawListMenus(
	cv *canvas.Canvas, area *layout.Rect, spec *style.Panel, names []string, vw *view, pal *style.Palette,
) {
	switch {
	case vw.menu.open:
		drawSourceMenu(cv, area, sourcePickerCol(area, spec), &vw.menu, pal)
	case vw.sort.open:
		drawSortMenu(cv, area, sortPickerCol(area, spec), names, &vw.sort, pal)
	default:
		// No menu is open.
	}
}

// sourcePickerCol returns the column the source menu's names start at under the source picker of
// the Albums, Artists, Tracks or Playlists panel. The column is 6 cells before the picker's arrow,
// where the picker's text starts for a five-letter source such as Local. The menu hangs from the
// arrow, so it opens at one place whichever source the picker names. The source menu boards of the
// Albums and Playlists views show it there.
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

// sortPickerCol returns the column of the sort picker's text in the top border of the Albums or
// the Tracks panel, which the sort menu's names line up under. The sort picker is the last of the
// menus, past its name in a wide panel.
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
