// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package table

import (
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/canvas"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/style"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/theme"
)

// Styles are the styles of one table row.
type Styles struct {
	// Primary styles the first column.
	Primary canvas.Style
	// Secondary styles the columns after the first, up to the table's others.
	Secondary canvas.Style
	// Other styles the columns from the table's others on.
	Other canvas.Style
	// Tag styles the tag after the first column's value.
	Tag canvas.Style
	// Marker styles the playing marker.
	Marker canvas.Style
	// Favorite styles the favorite's mark.
	Favorite canvas.Style
	// Failed styles the failed mark.
	Failed canvas.Style
	// Selected styles the selection mark.
	Selected canvas.Style
	// Scrolls reports whether the row's title scrolls around where it is cut, as the title of the
	// focused cursor row does.
	Scrolls bool
}

// PlainStyles returns the styles of a row away from the cursor.
//
// Parameters:
//   - data: the row, whose playing flag brightens the primary column and whose pending flag
//     dims it. A row the user picked draws every column in the accent, its primary column bold
//     while it plays.
//   - pal: the styles to draw with.
//
// Returns:
//   - Styles: the row's styles.
func PlainStyles(data *Row, pal *style.Palette) Styles {
	accent := pal.Style(theme.Accent, theme.Background, false)
	styles := Styles{
		Primary:   pal.Style(theme.Text, theme.Background, false),
		Secondary: pal.Style(theme.Text, theme.Background, false),
		Other:     pal.Style(theme.TextMuted, theme.Background, false),
		Tag:       pal.Style(theme.TextDim, theme.Background, false),
		Marker:    pal.Style(theme.Playing, theme.Background, false),
		Favorite:  accent,
		Failed:    pal.Style(theme.Error, theme.Background, false),
		Selected:  accent,
		Scrolls:   false,
	}

	switch {
	case data.Selected:
		styles.Primary = pal.Style(theme.Accent, theme.Background, data.Playing)
		styles.Secondary, styles.Other = accent, accent
	case data.Playing:
		styles.Primary = pal.Style(theme.Playing, theme.Background, true)
	case data.Pending:
		styles.Primary = pal.Style(theme.TextDim, theme.Background, false)
	default:
		// Other rows keep the body text.
	}

	return styles
}

// CursorStyles returns the styles of the row under the cursor. Its title scrolls around where it
// is cut while its panel has the focus.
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
		Tag:       selected,
		Marker:    selected,
		Favorite:  selected,
		Failed:    selected,
		Selected:  selected,
		Scrolls:   !pal.Blurred,
	}
}

// FailedStyles returns the styles of a row whose item would not play: every column in text-dim,
// and the failed mark in error.
//
// Parameters:
//   - pal: the styles to draw with.
//
// Returns:
//   - Styles: the styles.
func FailedStyles(pal *style.Palette) Styles {
	dim := pal.Style(theme.TextDim, theme.Background, false)

	return Styles{
		Primary: dim, Secondary: dim, Other: dim, Tag: dim, Marker: dim, Favorite: dim,
		Failed: pal.Style(theme.Error, theme.Background, false), Selected: dim, Scrolls: false,
	}
}

// cell returns the style of column i.
//
// Parameters:
//   - i: the column index.
//   - others: the first column in the other style.
//
// Returns:
//   - canvas.Style: the primary style for the first column, the secondary style up to others,
//     and the other style from others on.
func (r *Styles) cell(i, others int) canvas.Style {
	switch {
	case i == 0:
		return r.Primary
	case i < others:
		return r.Secondary
	default:
		return r.Other
	}
}
