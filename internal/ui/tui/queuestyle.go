// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package tui

import (
	"github.com/nicholas-fedor/gofi/internal/ui/theme"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/canvas"
)

// queueRole is where an entry stands in play order against the playing entry.
type queueRole int

// queueStyles are the styles of one Queue row.
type queueStyles struct {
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
	// queuePlayed is an entry before the playing one.
	queuePlayed queueRole = iota + 1
	// queuePlaying is the playing entry.
	queuePlaying
	// queueUpNext is an entry after the playing one, or any entry while nothing plays.
	queueUpNext
)

// queueRoleOf returns where the entry at a position stands against the playing entry.
//
// Parameters:
//   - at: the entry's position in play order.
//   - playing: the playing entry's position, or -1 when nothing plays.
//
// Returns:
//   - queueRole: queuePlayed before the playing entry, queuePlaying at it, and queueUpNext after
//     it or when nothing plays.
func queueRoleOf(at, playing int) queueRole {
	switch {
	case at == playing:
		return queuePlaying
	case at < playing:
		return queuePlayed
	default:
		return queueUpNext
	}
}

// queueRowStyles returns the styles of a row away from the cursor. Played entries are dim
// throughout. The playing entry's title is bold in the playing color. Numbers stay dim and
// lengths muted.
//
// Parameters:
//   - role: where the entry stands against the playing entry.
//   - pal: the styles to draw with.
//
// Returns:
//   - queueStyles: the row's styles.
func queueRowStyles(role queueRole, pal *palette) queueStyles {
	styles := queueStyles{
		marker:   pal.style(theme.Playing, theme.Background, false),
		index:    pal.dim,
		title:    pal.text,
		other:    pal.text,
		length:   pal.muted,
		favorite: pal.accent,
	}

	switch role {
	case queuePlayed:
		styles.title, styles.other, styles.length = pal.dim, pal.dim, pal.dim
	case queuePlaying:
		styles.title = pal.style(theme.Playing, theme.Background, true)
	default:
		// Up next entries keep the body text.
	}

	return styles
}

// queueGoneStyles returns the styles of a row away from the cursor whose entry its source found
// cannot play: dim throughout, as a YouTube playlist's detail draws such a video, with the
// playing marker and the favorite's mark in their own colors.
//
// Parameters:
//   - pal: the styles to draw with.
//
// Returns:
//   - queueStyles: the row's styles.
func queueGoneStyles(pal *palette) queueStyles {
	return queueStyles{
		marker:   pal.style(theme.Playing, theme.Background, false),
		index:    pal.dim,
		title:    pal.dim,
		other:    pal.dim,
		length:   pal.dim,
		favorite: pal.accent,
	}
}

// queueCursorStyles returns the styles of the row under the cursor, whatever its role.
//
// Parameters:
//   - pal: the styles to draw with.
//
// Returns:
//   - queueStyles: the row's styles, with a bold title.
func queueCursorStyles(pal *palette) queueStyles {
	return queueStyles{
		marker:   pal.cursor,
		index:    pal.cursor,
		title:    pal.cursorBold,
		other:    pal.cursor,
		length:   pal.cursor,
		favorite: pal.cursor,
	}
}
