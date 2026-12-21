// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package format

import (
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
)

// day is a day, for the ages of the added times.
const day = 24 * time.Hour

// TestAddedAgo covers the added time:
//   - each unit on either side of where it starts.
//   - a count of years, which the boards do not show yet.
//   - a time past the clock's.
//   - the zero times of an unknown added time and of a column that does not show.
func TestAddedAgo(t *testing.T) {
	t.Parallel()

	now := time.Date(2026, time.October, 9, 12, 0, 0, 0, time.UTC)

	// tests lists how long ago something was added with the text the column shows.
	tests := []struct {
		want string
		age  time.Duration
	}{
		{want: "just now", age: 0},
		{want: "just now", age: 59 * time.Minute},
		{want: "just now", age: -3 * time.Hour},
		{want: "1 h ago", age: time.Hour},
		{want: "23 h ago", age: 24*time.Hour - time.Second},
		{want: "yesterday", age: day},
		{want: "yesterday", age: 2*day - time.Second},
		{want: "2 d ago", age: 2 * day},
		{want: "6 d ago", age: 7*day - time.Second},
		{want: "1 wk ago", age: 7 * day},
		{want: "4 wk ago", age: 30 * day},
		{want: "1 mo ago", age: 31 * day},
		{want: "11 mo ago", age: 364 * day},
		{want: "1 yr ago", age: 365 * day},
		{want: "12 yr ago", age: 12*365*day + day},
	}

	for _, tt := range tests {
		t.Run(tt.age.String(), func(t *testing.T) {
			t.Parallel()

			assert.Equal(t, tt.want, AddedAgo(now.Add(-tt.age), now))
		})
	}

	assert.Empty(t, AddedAgo(time.Time{}, now), "an unknown added time")
	assert.Empty(t, AddedAgo(now, time.Time{}), "no clock where the column does not show")
}

// TestPlayedAgo covers when a play started, counted in the clock's zone.
//
// The first text that fits is now, the minutes, the hours of the same day, yesterday, the weekday
// of the last week, the day and month of this year, or the date of an earlier year. A play that
// starts after the clock's time reads "now".
func TestPlayedAgo(t *testing.T) {
	t.Parallel()

	now := time.Date(2026, time.October, 13, 20, 0, 0, 0, time.UTC)

	// tests lists how long before now a play started, with what the Played column says.
	tests := []struct {
		// ago is how long before now the play started.
		ago time.Duration
		// want is the text.
		want string
	}{
		{ago: 30 * time.Second, want: "now"},
		{ago: -time.Minute, want: "now"},
		{ago: 2 * time.Minute, want: "2 min ago"},
		{ago: 59 * time.Minute, want: "59 min ago"},
		{ago: time.Hour, want: "1 h ago"},
		{ago: 19 * time.Hour, want: "19 h ago"},
		{ago: 21 * time.Hour, want: "yesterday"},
		{ago: 44 * time.Hour, want: "yesterday"},
		{ago: 2 * 24 * time.Hour, want: "Sun"},
		{ago: 6 * 24 * time.Hour, want: "Wed"},
		{ago: 7 * 24 * time.Hour, want: "6 Oct"},
		{ago: 290 * 24 * time.Hour, want: "27 Dec 2025"},
	}

	for _, tt := range tests {
		t.Run(tt.want, func(t *testing.T) {
			t.Parallel()

			assert.Equal(t, tt.want, PlayedAgo(now.Add(-tt.ago), now))
		})
	}

	far := time.FixedZone("far", 10*60*60)
	noon := time.Date(2026, time.October, 13, 12, 0, 0, 0, time.UTC)
	assert.Equal(t, "8 h ago", PlayedAgo(noon, now))
	assert.Equal(t, "yesterday", PlayedAgo(noon, now.In(far)), "the dates are the clock's zone's")
	assert.Equal(t, 1, calendarDays(now.Add(-21*time.Hour), now))
}
