// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package queue

import (
	"testing"

	"github.com/stretchr/testify/assert"

	"github.com/nicholas-fedor/gofi/internal/ui/theme"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/designtest"
)

// TestRowStyles covers the styles of the rows, as the list rows component board shows them:
//   - played, playing and up next rows, and the cursor row.
//   - the favorite's mark in the accent away from the cursor, and in the selection colors on it.
//   - the rows an unavailable entry dims.
func TestRowStyles(t *testing.T) {
	t.Parallel()

	pal := designtest.Palette(t)
	playing := pal.Style(theme.Playing, theme.Background, false)
	playingBold := pal.Style(theme.Playing, theme.Background, true)

	// cases pairs a role with the styles of its rows.
	cases := []struct {
		name string
		want cellStyles
		role role
	}{
		{
			name: "played",
			want: cellStyles{
				marker: playing, index: pal.Dim, title: pal.Dim, other: pal.Dim, length: pal.Dim, favorite: pal.Accent,
			},
			role: rolePlayed,
		},
		{
			name: "playing",
			want: cellStyles{
				marker: playing, index: pal.Dim, title: playingBold, other: pal.Text, length: pal.Muted,
				favorite: pal.Accent,
			},
			role: rolePlaying,
		},
		{
			name: "up next",
			want: cellStyles{
				marker: playing, index: pal.Dim, title: pal.Text, other: pal.Text, length: pal.Muted,
				favorite: pal.Accent,
			},
			role: roleUpNext,
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			assert.Equal(t, tc.want, rowStyles(tc.role, pal))
		})
	}

	cursor := cursorStyles(pal)
	assert.Equal(t, pal.CursorBold, cursor.title)
	assert.Equal(t, pal.Cursor, cursor.other)
	assert.Equal(t, pal.Cursor, cursor.index)
	assert.Equal(t, pal.Cursor, cursor.favorite)

	gone := goneStyles(pal)
	assert.Equal(t, cellStyles{
		marker: playing, index: pal.Dim, title: pal.Dim, other: pal.Dim, length: pal.Dim, favorite: pal.Accent,
	}, gone)
}

// TestRoleOf covers the roles around the playing entry, and every entry being up next
// while nothing plays.
func TestRoleOf(t *testing.T) {
	t.Parallel()

	// cases pairs a position and the playing position with the role they give.
	cases := []struct {
		name    string
		at      int
		playing int
		want    role
	}{
		{name: "before", at: 2, playing: 5, want: rolePlayed},
		{name: "at", at: 5, playing: 5, want: rolePlaying},
		{name: "after", at: 6, playing: 5, want: roleUpNext},
		{name: "nothing plays", at: 0, playing: -1, want: roleUpNext},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			assert.Equal(t, tc.want, roleOf(tc.at, tc.playing))
		})
	}
}
