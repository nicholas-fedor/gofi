// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package tui

import (
	"testing"

	"github.com/stretchr/testify/assert"

	"github.com/nicholas-fedor/gofi/internal/playback"
	"github.com/nicholas-fedor/gofi/internal/sources"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/player"
)

// TestQueueText covers the title count, the footer and the lengths, including the empty queue,
// one track, nothing playing, an hour-long track, and radio stations, which read live in place of
// a length and count apart from the tracks, out of the minutes.
func TestQueueText(t *testing.T) {
	t.Parallel()

	board := queueBoardState()
	station := playback.Item{Source: sources.RadioKey, Ref: "http://radio.example/groove", Title: "Groove Salad"}
	stations := []playback.Entry{{Item: station, ID: 1}, {Item: station, ID: 2}}
	mixed := []playback.Entry{board.Queue[0], {Item: station, ID: 99}, board.Queue[1]}

	// cases pairs each formatter's call with the text it gives.
	cases := []struct {
		name string
		got  string
		want string
	}{
		{name: "board count", got: queueCount(board.Queue), want: "18 tracks · 1 h 38 min"},
		{name: "one track", got: queueCount(board.Queue[:1]), want: "1 track · 6 min"},
		{name: "empty count", got: queueCount(nil), want: ""},
		{name: "under an hour", got: queueTotal(mmss(38, 29)), want: "38 min"},
		{name: "rounded up", got: queueTotal(mmss(59, 31)), want: "1 h 0 min"},
		{name: "board footer", got: queueFooter(18, 5), want: "played 5 · up next 12"},
		{name: "nothing plays", got: queueFooter(18, -1), want: "played 0 · up next 18"},
		{name: "last plays", got: queueFooter(18, 17), want: "played 17 · up next 0"},
		{name: "empty footer", got: queueFooter(0, -1), want: ""},
		{name: "length", got: queueLength(&playback.Item{Duration: mmss(6, 5)}), want: "6:05"},
		{name: "hour-long", got: queueLength(&playback.Item{Duration: mmss(61, 2)}), want: "1:01:02"},
		{name: "unknown length", got: queueLength(&playback.Item{}), want: ""},
		{name: "live length", got: queueLength(&station), want: player.LiveLength},
		{name: "live up next", got: player.EntryLength(&station), want: player.LiveLength},
		{name: "unknown up next", got: player.EntryLength(&playback.Item{}), want: "0:00"},
		{name: "one station", got: queueCount(stations[:1]), want: "1 station"},
		{name: "stations", got: queueCount(stations), want: "2 stations"},
		{name: "tracks and a station", got: queueCount(mixed), want: "2 tracks · 11 min · 1 station"},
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
