// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package tui

import (
	"slices"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/internal/playback"
)

// TestIdleHintReadsWhole covers the idle hint at the players whose album row is too short for
// it: it flows from the artist's row on to the album's and reads whole, while a player with room
// keeps it on the album's row alone.
func TestIdleHintReadsWhole(t *testing.T) {
	t.Parallel()

	idle := playback.State{Volume: 1}

	// tests lists each window size with the info rows of its idle player.
	tests := []struct {
		// name names the case.
		name string
		// width and height are the window size.
		width, height int
		// rows are the title, artist and album rows of the player, from the top.
		rows [blockRows]string
	}{
		{
			name: "compact", width: 80, height: 24,
			rows: [blockRows]string{"   Nothing playing   ", "   Pick something from    ⇄", "   your library                   ╰"},
		},
		{
			name: "mini", width: 60, height: 12,
			rows: [blockRows]string{"  Nothing playing   ", "  Pick something   ⇄", "  from your library   "},
		},
		{
			name: "room to spare", width: 119, height: 27,
			rows: [blockRows]string{
				"   Nothing playing   ", "                                             ⇄", "   Pick something from your library                  ╰",
			},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			rows := renderRows(t, tt.width, tt.height, &idle)
			top := slices.IndexFunc(rows, func(row string) bool { return strings.Contains(row, idleTitle) })
			require.GreaterOrEqual(t, top, 0)

			info := rows[top : top+blockRows]

			for i, want := range tt.rows {
				assert.True(t, strings.HasPrefix(info[i], want), "row %d: %q", i, info[i])
				assert.NotContains(t, info[i], "…", "row %d", i)
			}
		})
	}
}
