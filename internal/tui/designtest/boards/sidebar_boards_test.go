// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package boards

import (
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"

	"github.com/nicholas-fedor/gofi/internal/playback"
	"github.com/nicholas-fedor/gofi/internal/tui/designtest"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/layout"
	panelview "github.com/nicholas-fedor/gofi/internal/tui/panel/view"
)

// sidebarOf returns the rows of the sidebar of a 120x36 frame, as plain text.
func sidebarOf(t *testing.T, st *playback.State, vw *boardView) []string {
	t.Helper()

	rows := strings.Split(render(120, 36, st, vw, designtest.Palette(t)).Plain(), "\n")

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

	// tests lists a change to the board's state with the rows the sidebar should draw, keyed by
	// row.
	tests := []struct {
		change func(vw *boardState)
		wants  map[int]string
		name   string
	}{
		{
			name:   "the boards",
			change: func(*boardState) {},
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
			name:   "another view",
			change: func(vw *boardState) { vw.tab = panelview.TabTracks },
			wants:  map[int]string{3: "│  ◉ Albums          2 │", 4: "│▎ ♪ Tracks          3 │"},
		},
		{
			name:   "the Sources view selects the SOURCES header",
			change: func(vw *boardState) { vw.tab = panelview.TabSources },
			wants:  map[int]string{3: "│  ◉ Albums          2 │", 9: "│▎ SOURCES           7 │"},
		},
		{
			name:   "the Playlists view",
			change: func(vw *boardState) { vw.tab, vw.active = panelview.TabPlaylists, -1 },
			wants:  map[int]string{3: "│  ◉ Albums          2 │", 5: "│▎ ◇ Playlists       4 │", 10: "│  ● Local       1,046 │"},
		},
		{
			name:   "the Search view selects no view",
			change: func(vw *boardState) { vw.search = shownSearch(t) },
			wants:  map[int]string{3: "│  ◉ Albums          2 │", 10: "│▎ ● Local       1,046 │"},
		},
		{
			name:   "another active source",
			change: func(vw *boardState) { vw.active = 2 },
			wants:  map[int]string{10: "│  ● Local       1,046 │", 12: "│▎ ● Navidrome   2,104 │"},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			st := designtest.HistoryState()
			b := designBoard(t, "albums-120x36-playing.txt")
			tt.change(&b)

			vw := registered(t, b)

			rows := sidebarOf(t, &st, &vw)
			for row, want := range tt.wants {
				assert.Equal(t, want, rows[row], "row %d", row)
			}
		})
	}
}
