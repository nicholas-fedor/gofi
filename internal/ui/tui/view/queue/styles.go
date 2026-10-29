// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package queue

import (
	"github.com/nicholas-fedor/gofi/internal/ui/theme"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/canvas"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/style"
)

// role is where an entry stands in play order against the playing entry.
type role int

// cellStyles are the styles of the cells of one Queue row.
type cellStyles struct {
	// marker styles the playing marker.
	marker canvas.Style
	// index styles the entry number.
	index canvas.Style
	// title styles the title.
	title canvas.Style
	// other styles the artist and the album.
	other canvas.Style
	// length styles the length.
	length canvas.Style
	// favorite styles the favorite's mark.
	favorite canvas.Style
}

// Roles of a Queue entry.
const (
	// rolePlayed is an entry before the playing one.
	rolePlayed role = iota + 1
	// rolePlaying is the playing entry.
	rolePlaying
	// roleUpNext is an entry after the playing one, or any entry while nothing plays.
	roleUpNext
)

// roleOf returns where the entry at a position stands against the playing entry.
//
// Parameters:
//   - at: the entry's position in play order.
//   - playing: the playing entry's position, or -1 when nothing plays.
//
// Returns:
//   - role: rolePlayed before the playing entry, rolePlaying at it, and roleUpNext after
//     it or when nothing plays.
func roleOf(at, playing int) role {
	switch {
	case at == playing:
		return rolePlaying
	case at < playing:
		return rolePlayed
	default:
		return roleUpNext
	}
}

// rowStyles returns the styles of a row away from the cursor. Played entries are dim
// throughout. The playing entry's title is bold in the playing color. Numbers stay dim and
// lengths muted.
//
// Parameters:
//   - where: where the entry stands against the playing entry.
//   - pal: the styles to draw with.
//
// Returns:
//   - cellStyles: the row's styles.
func rowStyles(where role, pal *style.Palette) cellStyles {
	styles := cellStyles{
		marker:   pal.Style(theme.Playing, theme.Background, false),
		index:    pal.Dim,
		title:    pal.Text,
		other:    pal.Text,
		length:   pal.Muted,
		favorite: pal.Accent,
	}

	switch where {
	case rolePlayed:
		styles.title, styles.other, styles.length = pal.Dim, pal.Dim, pal.Dim
	case rolePlaying:
		styles.title = pal.Style(theme.Playing, theme.Background, true)
	default:
		// Up next entries keep the body text.
	}

	return styles
}

// goneStyles returns the styles of a row away from the cursor whose entry its source found
// cannot play. The row is dim throughout, as a YouTube playlist's detail draws such a video.
// The playing marker and the favorite's mark keep their own colors.
//
// Parameters:
//   - pal: the styles to draw with.
//
// Returns:
//   - cellStyles: the row's styles.
func goneStyles(pal *style.Palette) cellStyles {
	return cellStyles{
		marker:   pal.Style(theme.Playing, theme.Background, false),
		index:    pal.Dim,
		title:    pal.Dim,
		other:    pal.Dim,
		length:   pal.Dim,
		favorite: pal.Accent,
	}
}

// cursorStyles returns the styles of the row under the cursor, whatever its role.
//
// Parameters:
//   - pal: the styles to draw with.
//
// Returns:
//   - cellStyles: the row's styles, with a bold title.
func cursorStyles(pal *style.Palette) cellStyles {
	return cellStyles{
		marker:   pal.Cursor,
		index:    pal.Cursor,
		title:    pal.CursorBold,
		other:    pal.Cursor,
		length:   pal.Cursor,
		favorite: pal.Cursor,
	}
}
