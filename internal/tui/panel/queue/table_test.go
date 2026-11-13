// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package queue

import (
	"testing"

	"github.com/stretchr/testify/assert"

	"github.com/nicholas-fedor/gofi/internal/playback/queue"
	"github.com/nicholas-fedor/gofi/internal/source"
	"github.com/nicholas-fedor/gofi/internal/tui/components/caption"
	"github.com/nicholas-fedor/gofi/internal/tui/designtest"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/layout"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/theme"
	"github.com/nicholas-fedor/gofi/internal/tui/player"
)

// TestColumnsOf covers the columns at the board's width, at the compact layout's width, and
// for a queue whose numbers need four digits.
func TestColumnsOf(t *testing.T) {
	t.Parallel()

	// cases pairs the inside of a panel and a queue length with the columns they give.
	cases := []struct {
		name   string
		inside layout.Rect
		want   columns
		count  int
	}{
		{
			name:   "board",
			inside: layout.Rect{Col: 25, Row: 2, Width: 94, Height: 27},
			want: columns{
				marker: 25, indexEnd: 29, title: 31, titleWidth: 30, artist: 63, artistWidth: 22,
				album: 87, albumWidth: 23, lengthEnd: 118,
			},
			count: 18,
		},
		{
			name:   "compact",
			inside: layout.Rect{Col: 1, Row: 1, Width: 78, Height: 13},
			want: columns{
				marker: 1, indexEnd: 5, title: 7, titleWidth: 24, artist: 33, artistWidth: 17,
				album: 52, albumWidth: 18, lengthEnd: 78,
			},
			count: 18,
		},
		{
			name:   "thousand entries",
			inside: layout.Rect{Col: 25, Row: 2, Width: 94, Height: 27},
			want: columns{
				marker: 25, indexEnd: 30, title: 32, titleWidth: 30, artist: 64, artistWidth: 22,
				album: 88, albumWidth: 22, lengthEnd: 118,
			},
			count: 1000,
		},
		{
			name:   "too narrow",
			inside: layout.Rect{Col: 1, Row: 1, Width: 10, Height: 4},
			want: columns{
				marker: 1, indexEnd: 5, title: 7, titleWidth: 0, artist: 7, artistWidth: 0,
				album: 7, albumWidth: 0, lengthEnd: 10,
			},
			count: 3,
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			assert.Equal(t, tc.want, columnsOf(&tc.inside, tc.count))
		})
	}
}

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

// TestText covers the title count, the footer and the lengths. The cases include the empty
// queue, one track, nothing playing and an hour-long track. They also include radio stations,
// which read live in place of a length. Stations count apart from the tracks, out of the
// minutes.
func TestText(t *testing.T) {
	t.Parallel()

	board := designtest.QueueState()
	station := queue.Item{Source: source.RadioKey, Ref: "http://radio.example/groove", Title: "Groove Salad"}
	stations := []queue.Entry{{Item: station, ID: 1}, {Item: station, ID: 2}}
	mixed := []queue.Entry{board.Queue[0], {Item: station, ID: 99}, board.Queue[1]}

	// cases pairs each formatter's call with the text it gives.
	cases := []struct {
		name string
		got  string
		want string
	}{
		{name: "board count", got: countText(board.Queue), want: "18 tracks · 1 h 38 min"},
		{name: "one track", got: countText(board.Queue[:1]), want: "1 track · 6 min"},
		{name: "empty count", got: countText(nil), want: ""},
		{name: "under an hour", got: totalText(designtest.MinSec(38, 29)), want: "38 min"},
		{name: "rounded up", got: totalText(designtest.MinSec(59, 31)), want: "1 h 0 min"},
		{name: "board footer", got: footerText(18, 5), want: "played 5 · up next 12"},
		{name: "nothing plays", got: footerText(18, -1), want: "played 0 · up next 18"},
		{name: "last plays", got: footerText(18, 17), want: "played 17 · up next 0"},
		{name: "empty footer", got: footerText(0, -1), want: ""},
		{name: "length", got: lengthText(&queue.Item{Duration: designtest.MinSec(6, 5)}), want: "6:05"},
		{name: "hour-long", got: lengthText(&queue.Item{Duration: designtest.MinSec(61, 2)}), want: "1:01:02"},
		{name: "unknown length", got: lengthText(&queue.Item{}), want: ""},
		{name: "live length", got: lengthText(&station), want: caption.LiveLength},
		{name: "live up next", got: caption.EntryLength(&station), want: caption.LiveLength},
		{name: "unknown up next", got: caption.EntryLength(&queue.Item{}), want: "0:00"},
		{name: "one station", got: countText(stations[:1]), want: "1 station"},
		{name: "stations", got: countText(stations), want: "2 stations"},
		{name: "tracks and a station", got: countText(mixed), want: "2 tracks · 11 min · 1 station"},
		{name: "summary of stations", got: player.QueueSummary(stations), want: "2 · live"},
		{name: "summary of both", got: player.QueueSummary(mixed), want: "3 · 11 min"},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			assert.Equal(t, tc.want, tc.got)
		})
	}
}
