// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package boards

import (
	"strings"
	"testing"
	"testing/synctest"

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
// the Albums view and Local as the boards show, another view and another active source. gofi's
// built-in lists follow the views. The SOURCES header stands for the Sources view. While the
// Playlists view lists gofi's own playlists, the sidebar leaves the sources unselected. While the
// Search view shows, it leaves the views unselected.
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
				8:  "│  ☆ Favorites         │",
				9:  "│  ↺ Recently played   │",
				11: "│  SOURCES           7 │",
				12: "│▎ ● Local       1,046 │",
				13: "│  ● Jellyfin          │",
				15: "│  ▲ Plex      sign in │",
				16: "│  + Add source        │",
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
			wants: map[int]string{3: "│  ◉ Albums          2 │", 11: "│▎ SOURCES           7 │"},
		},
		{
			name:  "the Playlists view",
			keys:  []string{panelview.TabPlaylists.Key()},
			wants: map[int]string{3: "│  ◉ Albums          2 │", 5: "│▎ ◇ Playlists       4 │", 12: "│  ● Local             │"},
		},
		{
			name:  "the Search view selects no view",
			keys:  []string{keymap.Search},
			wants: map[int]string{3: "│  ◉ Albums          2 │", 12: "│▎ ● Local       1,046 │"},
		},
		{
			name:  "another active source",
			keys:  []string{keymap.SourceMenu, keymap.Down, keymap.Down, keymap.Enter},
			wants: map[int]string{12: "│  ● Local       1,046 │", 14: "│▎ ● Navidrome   2,104 │"},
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

// TestSidebarLists covers gofi's built-in lists in the sidebar. A click on Favorites opens its
// detail on the Playlists view and selects its row in the Playlists view's place. Esc goes back to
// gofi's own playlists, and Playlists is selected again. The board keeps no plays, so gofi's own
// playlists list no Recently played, and a click on its row shows them without a detail.
func TestSidebarLists(t *testing.T) {
	t.Parallel()

	synctest.Test(t, func(t *testing.T) {
		board := "albums-120x36-playing"
		r := buildOf(t, board)(t, board, 120, 36)

		r.ClickAlone(r.Cell("☆ Favorites"))

		rows := r.Lines()
		assert.Contains(t, rows[0], "gofi › Playlists › Favorites", "the detail opens")
		assert.True(t, strings.HasPrefix(rows[8], "│▎ ☆ Favorites"), "%q selects Favorites", rows[8])
		assert.True(t, strings.HasPrefix(rows[5], "│  ◇ Playlists"), "%q leaves Playlists", rows[5])

		r.Press(keymap.Esc)

		rows = r.Lines()
		assert.Contains(t, rows[0], "gofi › Playlists")
		assert.NotContains(t, rows[0], "Favorites", "esc goes back to gofi's own playlists")
		assert.True(t, strings.HasPrefix(rows[5], "│▎ ◇ Playlists"), "%q selects Playlists", rows[5])

		r.Press(panelview.TabAlbums.Key())
		r.ClickAlone(r.Cell("↺ Recently played"))

		rows = r.Lines()
		assert.Contains(t, rows[0], "gofi › Playlists")
		assert.NotContains(t, rows[0], "Recently played", "no row of it lists, so no detail opens")
		assert.True(t, strings.HasPrefix(rows[9], "│  ↺ Recently played"), "%q is not selected", rows[9])
	})
}
