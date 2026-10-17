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
	playing := pal.Style(theme.Playing, theme.Background, false)
	playingBold := pal.Style(theme.Playing, theme.Background, true)

	// cases pairs a role with the styles of its rows.
	cases := []struct {
		name string
		want queueStyles
		role queueRole
	}{
		{
			name: "played",
			want: queueStyles{
				marker: playing, index: pal.Dim, title: pal.Dim, other: pal.Dim, length: pal.Dim, favorite: pal.Accent,
			},
			role: queuePlayed,
		},
		{
			name: "playing",
			want: queueStyles{
				marker: playing, index: pal.Dim, title: playingBold, other: pal.Text, length: pal.Muted,
				favorite: pal.Accent,
			},
			role: queuePlaying,
		},
		{
			name: "up next",
			want: queueStyles{
				marker: playing, index: pal.Dim, title: pal.Text, other: pal.Text, length: pal.Muted,
				favorite: pal.Accent,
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
	assert.Equal(t, pal.CursorBold, cursor.title)
	assert.Equal(t, pal.Cursor, cursor.other)
	assert.Equal(t, pal.Cursor, cursor.index)
	assert.Equal(t, pal.Cursor, cursor.favorite)

	gone := queueGoneStyles(pal)
	assert.Equal(t, queueStyles{
		marker: playing, index: pal.Dim, title: pal.Dim, other: pal.Dim, length: pal.Dim, favorite: pal.Accent,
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
