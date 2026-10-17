// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package tui

import (
	"testing"

	"github.com/stretchr/testify/assert"

	"github.com/nicholas-fedor/gofi/internal/ui/theme"
)

// TestQueueRowStyles covers the styles of played, playing and up next rows, and of the cursor
// row, as the list rows component board shows them, with the favorite's mark in the accent away
// from the cursor and in the selection colors on it, and the rows an unavailable entry dims.
func TestQueueRowStyles(t *testing.T) {
	t.Parallel()

	pal := gofiPalette(t)
	playing := pal.style(theme.Playing, theme.Background, false)
	playingBold := pal.style(theme.Playing, theme.Background, true)

	// cases pairs a role with the styles of its rows.
	cases := []struct {
		name string
		want queueStyles
		role queueRole
	}{
		{
			name: "played",
			want: queueStyles{
				marker: playing, index: pal.dim, title: pal.dim, other: pal.dim, length: pal.dim, favorite: pal.accent,
			},
			role: queuePlayed,
		},
		{
			name: "playing",
			want: queueStyles{
				marker: playing, index: pal.dim, title: playingBold, other: pal.text, length: pal.muted,
				favorite: pal.accent,
			},
			role: queuePlaying,
		},
		{
			name: "up next",
			want: queueStyles{
				marker: playing, index: pal.dim, title: pal.text, other: pal.text, length: pal.muted,
				favorite: pal.accent,
			},
			role: queueUpNext,
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			assert.Equal(t, tc.want, queueRowStyles(tc.role, pal))
		})
	}

	cursor := queueCursorStyles(pal)
	assert.Equal(t, pal.cursorBold, cursor.title)
	assert.Equal(t, pal.cursor, cursor.other)
	assert.Equal(t, pal.cursor, cursor.index)
	assert.Equal(t, pal.cursor, cursor.favorite)

	gone := queueGoneStyles(pal)
	assert.Equal(t, queueStyles{
		marker: playing, index: pal.dim, title: pal.dim, other: pal.dim, length: pal.dim, favorite: pal.accent,
	}, gone)
}

// TestQueueRoleOf covers the roles around the playing entry, and every entry being up next
// while nothing plays.
func TestQueueRoleOf(t *testing.T) {
	t.Parallel()

	// cases pairs a position and the playing position with the role they give.
	cases := []struct {
		name    string
		at      int
		playing int
		want    queueRole
	}{
		{name: "before", at: 2, playing: 5, want: queuePlayed},
		{name: "at", at: 5, playing: 5, want: queuePlaying},
		{name: "after", at: 6, playing: 5, want: queueUpNext},
		{name: "nothing plays", at: 0, playing: -1, want: queueUpNext},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			assert.Equal(t, tc.want, queueRoleOf(tc.at, tc.playing))
		})
	}
}
