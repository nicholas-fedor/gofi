// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package queue

import (
	"testing"

	"github.com/stretchr/testify/assert"

	"github.com/nicholas-fedor/gofi/internal/ui/tui/layout"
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
