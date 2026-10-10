// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package tui

import (
	"testing"

	"github.com/stretchr/testify/assert"
)

// TestQueueText covers the title count, the footer and the lengths, including the empty queue,
// one track, nothing playing, an hour-long track and a radio station of unknown length.
func TestQueueText(t *testing.T) {
	t.Parallel()

	board := queueBoardState()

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
		{name: "length", got: queueLength(mmss(6, 5)), want: "6:05"},
		{name: "hour-long", got: queueLength(mmss(61, 2)), want: "1:01:02"},
		{name: "unknown length", got: queueLength(0), want: ""},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			assert.Equal(t, tc.want, tc.got)
		})
	}
}
