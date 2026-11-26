// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package boards

import (
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"

	"github.com/nicholas-fedor/gofi/internal/tui/designtest/rig"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/keymap"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/layout"
	panelview "github.com/nicholas-fedor/gofi/internal/tui/panel/view"
)

// sidebarOf returns the rows of the sidebar of a 120x36 frame of the Albums board, as plain text,
// after the keys are pressed.
//
// Parameters:
//   - t: the test.
//   - keys: the keys, such as 3 to open the Tracks view.
//
// Returns:
//   - []string: the rows, each as wide as the sidebar.
func sidebarOf(t *testing.T, keys ...string) []string {
	t.Helper()

	pressed := func(t *testing.T, board string, width, height int) *rig.Rig {
		t.Helper()

		r := buildOf(t, board)(t, board, width, height)
		r.Press(keys...)

		return r
	}

	rows := strings.Split(drawn(t, pressed, "albums-120x36-playing", 120, 36, nil).Plain(), "\n")

	for i := range rows {
		rows[i] = string([]rune(rows[i])[:layout.SidebarWidth])
	}

	return rows
}

// TestSidebarSelection covers the sidebar selecting the open view and the active source. It covers
// the Albums view and Local as the boards show, another view and another active source. The SOURCES
// header stands for the Sources view. The Playlists view has no source for gofi's own playlists. No
// view is selected while the Search view shows.
func TestSidebarSelection(t *testing.T) {
	t.Parallel()

	// tests lists the keys that change the board's state with the rows the sidebar should draw,
	// keyed by row.
	tests := []struct {
		wants map[int]string
		name  string
		keys  []string
	}{
		{
			name: "the boards",
			keys: nil,
			wants: map[int]string{
				1:  "╭─ Library ────────────╮",
				2:  "│  ♫ Artists         1 │",
				3:  "│▎ ◉ Albums          2 │",
				5:  "│  ◇ Playlists       4 │",
				6:  "│  ≡ Queue 18        5 │",
				9:  "│  SOURCES           7 │",
				10: "│▎ ● Local       1,046 │",
				11: "│  ● Jellyfin          │",
				13: "│  ▲ Plex      sign in │",
				14: "│  + Add source        │",
				28: "│  ⚙ Settings          │",
				29: "╰──────────────────────╯",
			},
		},
		{
			name:  "another view",
			keys:  []string{panelview.TabTracks.Key()},
			wants: map[int]string{3: "│  ◉ Albums          2 │", 4: "│▎ ♪ Tracks          3 │"},
		},
		{
			name:  "the Sources view selects the SOURCES header",
			keys:  []string{panelview.TabSources.Key()},
			wants: map[int]string{3: "│  ◉ Albums          2 │", 9: "│▎ SOURCES           7 │"},
		},
		{
			name:  "the Playlists view",
			keys:  []string{panelview.TabPlaylists.Key()},
			wants: map[int]string{3: "│  ◉ Albums          2 │", 5: "│▎ ◇ Playlists       4 │", 10: "│  ● Local             │"},
		},
		{
			name:  "the Search view selects no view",
			keys:  []string{keymap.Search},
			wants: map[int]string{3: "│  ◉ Albums          2 │", 10: "│▎ ● Local       1,046 │"},
		},
		{
			name:  "another active source",
			keys:  []string{keymap.SourceMenu, keymap.Down, keymap.Down, keymap.Enter},
			wants: map[int]string{10: "│  ● Local       1,046 │", 12: "│▎ ● Navidrome   2,104 │"},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			rows := sidebarOf(t, tt.keys...)
			for row, want := range tt.wants {
				assert.Equal(t, want, rows[row], "row %d", row)
			}
		})
	}
}
