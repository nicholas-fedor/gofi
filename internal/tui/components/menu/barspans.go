// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package menu

import (
	"strings"

	"github.com/nicholas-fedor/gofi/internal/tui/foundations/canvas"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/layout"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/style"
)

// markPickers marks both pickers in a panel's top border, each with a zone of its own.
//
// Parameters:
//   - cv: the canvas to mark.
//   - area: the panel, including its border.
//   - menus: the pickers as the border shows them.
func markPickers(cv *canvas.Canvas, area *layout.Rect, menus []style.Segment) {
	source, order, _ := spans(area, menus)

	cv.MarkHover(source.Col, source.Row, source.Width, source.Height, pickerZone{Menu: sourcePicker})
	cv.MarkHover(order.Col, order.Row, order.Width, order.Height, pickerZone{Menu: sortPicker})
}

// markFavorites marks the favorites toggle in a panel's top border with its zone, where it shows.
//
// Parameters:
//   - cv: the canvas to mark.
//   - area: the panel, including its border.
//   - menus: the pickers as the border shows them.
func markFavorites(cv *canvas.Canvas, area *layout.Rect, menus []style.Segment) {
	_, _, favorites := spans(area, menus)
	if favorites.Width > 0 {
		cv.MarkHover(favorites.Col, favorites.Row, favorites.Width, favorites.Height, favoritesZone{})
	}
}

// markSourcePicker marks the source picker alone in a panel's top border, with its zone.
//
// Parameters:
//   - cv: the canvas to mark.
//   - area: the panel, including its border.
//   - menus: the pickers as the border shows them.
func markSourcePicker(cv *canvas.Canvas, area *layout.Rect, menus []style.Segment) {
	source, _, _ := spans(area, menus)

	cv.MarkHover(source.Col, source.Row, source.Width, source.Height, pickerZone{Menu: sourcePicker})
}

// sortCol returns the column of the sort picker's text in a panel's top border, where the sort
// menu's names start.
//
// Parameters:
//   - area: the panel, including its border.
//   - menus: the pickers as the border shows them.
//
// Returns:
//   - int: the column.
func sortCol(area *layout.Rect, menus []style.Segment) int {
	col, upTo := style.MenusCol(area, menus), 0

	for i, seg := range menus {
		if strings.HasSuffix(seg.Text, style.MenuArrow) {
			upTo = i
		}
	}

	for _, seg := range menus[:upTo] {
		col += canvas.Width(seg.Text)
	}

	return col
}

// sourceCol returns the column the source menu's names start at, 6 cells before the source
// picker's arrow. That puts the names under the picker's name when it is five cells wide, such as
// Local, as the source menu boards show.
//
// Parameters:
//   - area: the panel, including its border.
//   - menus: the pickers as the border shows them.
//
// Returns:
//   - int: the column.
func sourceCol(area *layout.Rect, menus []style.Segment) int {
	col := style.MenusCol(area, menus)

	for _, seg := range menus {
		width := canvas.Width(seg.Text)
		if strings.HasSuffix(seg.Text, style.MenuArrow) {
			return col + width - 1 - arrowLead
		}

		col += width
	}

	return col
}

// spans returns where the pickers are in a panel's top border. The source picker runs from the
// start of the menus to the first separator, the sort picker from after it to the next separator
// or the end, and the favorites toggle from after the second separator to the end. Menus without
// a separator are the source picker whole.
//
// Parameters:
//   - area: the panel, including its border.
//   - menus: the pickers as the border shows them.
//
// Returns:
//   - source: the source picker's span.
//   - order: the sort picker's span, or the zero layout.Rect for none.
//   - favorites: the favorites toggle's span, or the zero layout.Rect for none.
//
//nolint:nonamedreturns // Same-type returns need names.
func spans(area *layout.Rect, menus []style.Segment) (source, order, favorites layout.Rect) {
	start := style.MenusCol(area, menus)
	col := start
	starts, ends := []int{start}, []int{}

	for _, seg := range menus {
		width := canvas.Width(seg.Text)
		if seg.Text == style.Separator {
			starts, ends = append(starts, col+width), append(ends, col)
		}

		col += width
	}

	ends = append(ends, start+style.MenusWidth(menus))

	span := func(at int) layout.Rect {
		if at >= len(starts) {
			return layout.Rect{}
		}

		return layout.Rect{Col: starts[at], Row: area.Row, Width: ends[at] - starts[at], Height: 1}
	}

	// The pickers and the toggle take the spans between the separators, in order.
	const (
		sourceAt = iota
		orderAt
		favoritesAt
	)

	return span(sourceAt), span(orderAt), span(favoritesAt)
}
