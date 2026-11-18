// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package player

import (
	"testing"
	"time"

	"github.com/stretchr/testify/assert"

	"github.com/nicholas-fedor/gofi/internal/tui/foundations/layout"
)

// TestBarPosition covers the position each column of the bar stands for:
//   - the first column is the start.
//   - each column is a step of the length over the width.
//   - the last column is a step short of the end.
//   - columns past either end stand for the ends.
func TestBarPosition(t *testing.T) {
	t.Parallel()

	bar := layout.Rect{Col: 10, Row: 0, Width: 20, Height: 1}

	// tests lists each column with the position it stands for in a 100 s track.
	tests := []struct {
		col  int
		want time.Duration
	}{
		{col: 10, want: 0},
		{col: 15, want: 25 * time.Second},
		{col: 29, want: 95 * time.Second},
		{col: 3, want: 0},
		{col: 60, want: 95 * time.Second},
	}

	for _, tt := range tests {
		assert.Equal(t, tt.want, barPosition(&bar, tt.col, 100*time.Second), "column %d", tt.col)
	}

	assert.Zero(t, barPosition(&layout.Rect{Col: 0, Row: 0, Width: 0, Height: 1}, 0, time.Minute), "a bar of no width")
}
