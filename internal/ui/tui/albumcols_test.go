// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package tui

import (
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
)

// TestAddedText covers each unit of the added time on either side of where it starts, the
// years no board shows yet, a time past the clock's, and the zero times of an unknown added time
// and of a column that does not show. Every text fits the column.
func TestAddedText(t *testing.T) {
	t.Parallel()

	now := designNow()

	// tests lists how long ago an album was added with the text the column shows.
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

			got := addedText(now.Add(-tt.age), now)

			assert.Equal(t, tt.want, got)
			assert.LessOrEqual(t, len([]rune(got)), addedWidth)
		})
	}

	assert.Empty(t, addedText(time.Time{}, now), "an unknown added time")
	assert.Empty(t, addedText(now, time.Time{}), "no clock where the column does not show")
}
