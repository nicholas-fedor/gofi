// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package queue

import (
	"testing"

	"github.com/stretchr/testify/assert"

	"github.com/nicholas-fedor/gofi/internal/playback"
	"github.com/nicholas-fedor/gofi/internal/source"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/designtest"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/player"
)

// TestText covers the title count, the footer and the lengths. The cases include the empty
// queue, one track, nothing playing and an hour-long track. They also include radio stations,
// which read live in place of a length. Stations count apart from the tracks, out of the
// minutes.
func TestText(t *testing.T) {
	t.Parallel()

	board := designtest.QueueState()
	station := playback.Item{Source: source.RadioKey, Ref: "http://radio.example/groove", Title: "Groove Salad"}
	stations := []playback.Entry{{Item: station, ID: 1}, {Item: station, ID: 2}}
	mixed := []playback.Entry{board.Queue[0], {Item: station, ID: 99}, board.Queue[1]}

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
		{name: "length", got: lengthText(&playback.Item{Duration: designtest.MinSec(6, 5)}), want: "6:05"},
		{name: "hour-long", got: lengthText(&playback.Item{Duration: designtest.MinSec(61, 2)}), want: "1:01:02"},
		{name: "unknown length", got: lengthText(&playback.Item{}), want: ""},
		{name: "live length", got: lengthText(&station), want: player.LiveLength},
		{name: "live up next", got: player.EntryLength(&station), want: player.LiveLength},
		{name: "unknown up next", got: player.EntryLength(&playback.Item{}), want: "0:00"},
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
