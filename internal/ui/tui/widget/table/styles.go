// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package table

import (
	"github.com/nicholas-fedor/gofi/internal/ui/theme"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/canvas"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/style"
)

// Styles are the styles of one table row.
type Styles struct {
	// Primary styles the first column.
	Primary canvas.Style
	// Secondary styles the columns after the first, up to the table's others.
	Secondary canvas.Style
	// Other styles the columns from the table's others on.
	Other canvas.Style
	// Marker styles the playing marker.
	Marker canvas.Style
	// Favorite styles the favorite's mark.
	Favorite canvas.Style
}

// PlainStyles returns the styles of a row away from the cursor.
//
// Parameters:
//   - data: the row, whose playing flag brightens the primary column and whose pending flag
//     dims it.
//   - pal: the styles to draw with.
//
// Returns:
//   - Styles: the row's styles.
func PlainStyles(data *Row, pal *style.Palette) Styles {
	primary := pal.Style(theme.Text, theme.Background, false)

	switch {
	case data.Playing:
		primary = pal.Style(theme.Playing, theme.Background, true)
	case data.Pending:
		primary = pal.Style(theme.TextDim, theme.Background, false)
	default:
		// Other rows keep the body text.
	}

	return Styles{
		Primary:   primary,
		Secondary: pal.Style(theme.Text, theme.Background, false),
		Other:     pal.Style(theme.TextMuted, theme.Background, false),
		Marker:    pal.Style(theme.Playing, theme.Background, false),
		Favorite:  pal.Style(theme.Accent, theme.Background, false),
	}
}

// CursorStyles returns the styles of the row under the cursor.
//
// Parameters:
//   - pal: the styles to draw with.
//
// Returns:
//   - Styles: the row's styles.
func CursorStyles(pal *style.Palette) Styles {
	selected := pal.Style(theme.SelectionFg, theme.SelectionBg, false)

	return Styles{
		Primary:   pal.Style(theme.SelectionFg, theme.SelectionBg, true),
		Secondary: selected,
		Other:     selected,
		Marker:    selected,
		Favorite:  selected,
	}
}

// Cell returns the style of column i.
//
// Parameters:
//   - i: the column index.
//   - others: the first column in the other style.
//
// Returns:
//   - canvas.Style: the primary style for the first column, the secondary style up to others,
//     and the other style from others on.
func (r *Styles) Cell(i, others int) canvas.Style {
	switch {
	case i == 0:
		return r.Primary
	case i < others:
		return r.Secondary
	default:
		return r.Other
	}
}
