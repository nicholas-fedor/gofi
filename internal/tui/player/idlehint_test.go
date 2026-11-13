// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package player

import (
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"

	"github.com/nicholas-fedor/gofi/internal/tui/foundations/canvas"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/layout"
)

// TestDrawIdleHint covers the idle hint on the album's row where it fits. Where that row is too
// short, the hint flows from the artist's row on to the album's. It is cut only where it still
// does not fit.
func TestDrawIdleHint(t *testing.T) {
	t.Parallel()

	pal := gofiPalette(t)

	// tests lists where each row ends with the rows the hint takes.
	tests := []struct {
		// name names the case.
		name string
		// ends are the columns just right of the space for each row.
		ends [layout.BlockRows]int
		// want are the rows.
		want []string
	}{
		{
			name: "room", ends: [layout.BlockRows]int{40, 40, 40},
			want: []string{"", "", "Pick something from your library"},
		},
		{
			name: "flows", ends: [layout.BlockRows]int{20, 16, 20},
			want: []string{"", "Pick something", "from your library"},
		},
		{
			name: "cut", ends: [layout.BlockRows]int{10, 5, 10},
			want: []string{"", "Pick", "something…"},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			cv := canvas.New(40, layout.BlockRows, pal.Base)
			drawIdleHint(cv, 0, 0, tt.ends, pal)

			rows := strings.Split(cv.Plain(), "\n")
			for i, want := range tt.want {
				assert.Equal(t, want, strings.TrimRight(rows[i], " "), "row %d", i)
			}

			assert.Equal(t, pal.Dim, cv.StyleAt(0, layout.BlockRows-1))
		})
	}
}
