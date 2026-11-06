// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package tui

import (
	"fmt"
	"strconv"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"

	"github.com/nicholas-fedor/gofi/internal/playback"
	"github.com/nicholas-fedor/gofi/internal/source"
	"github.com/nicholas-fedor/gofi/internal/ui/theme"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/canvas"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/designtest"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/dialog/signin"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/layout"
	tuiview "github.com/nicholas-fedor/gofi/internal/ui/tui/view"
)

// sidebarCanvas draws the sidebar alone on a canvas as wide as it. The sidebar starts on the
// canvas's second row, as the full layout places it below the header.
func sidebarCanvas(t *testing.T, height int, st *playback.State, vw *view) *canvas.Canvas {
	t.Helper()

	pal := designtest.Palette(t)
	cv := canvas.New(layout.SidebarWidth, height, pal.Base)

	drawSidebar(cv, &layout.Rect{Col: 0, Row: fullTop, Width: layout.SidebarWidth, Height: height - fullTop}, st, vw, pal)

	return cv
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
		change func(vw *view)
		wants  map[int]string
		name   string
	}{
		{
			name:   "the boards",
			change: func(*view) {},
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
			change: func(vw *view) { vw.tab = tabTracks },
			wants:  map[int]string{3: "│  ◉ Albums          2 │", 4: "│▎ ♪ Tracks          3 │"},
		},
		{
			name:   "the Sources view selects the SOURCES header",
			change: func(vw *view) { vw.tab = tabSources },
			wants:  map[int]string{3: "│  ◉ Albums          2 │", 9: "│▎ SOURCES           7 │"},
		},
		{
			name:   "the Playlists view",
			change: func(vw *view) { vw.tab, vw.active = tabPlaylists, -1 },
			wants:  map[int]string{3: "│  ◉ Albums          2 │", 5: "│▎ ◇ Playlists       4 │", 10: "│  ● Local       1,046 │"},
		},
		{
			name:   "the Search view selects no view",
			change: func(vw *view) { vw.search = shownSearch(t) },
			wants:  map[int]string{3: "│  ◉ Albums          2 │", 10: "│▎ ● Local       1,046 │"},
		},
		{
			name:   "another active source",
			change: func(vw *view) { vw.active = 2 },
			wants:  map[int]string{10: "│  ● Local       1,046 │", 12: "│▎ ● Navidrome   2,104 │"},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			st := designtest.HistoryState()
			vw := designView(t, "albums-120x36-playing.txt")
			tt.change(&vw)

			rows := strings.Split(sidebarCanvas(t, 30, &st, &vw).Plain(), "\n")
			for row, want := range tt.wants {
				assert.Equal(t, want, rows[row], "row %d", row)
			}
		})
	}
}

// TestSidebarFit covers the sidebar cutting long source names before their counts. It leaves out
// the queue length of an empty queue. It keeps the sources that do not fit above Settings out,
// along with the row that adds a source.
func TestSidebarFit(t *testing.T) {
	t.Parallel()

	vw := designView(t, "albums-120x36-playing.txt")
	vw.lineup[0].Name = "a very long server name"
	vw.lineup[1].Name = "another very long server name"

	for i := range 12 {
		vw.lineup = append(vw.lineup, tuiview.Choice{
			Key: "s" + strconv.Itoa(i), Name: "server " + strconv.Itoa(i), Count: 0, Status: source.StatusUnchecked,
			Counted: false,
		})
	}

	// The lowest full layout's sidebar is 21 rows tall.
	rows := strings.Split(sidebarCanvas(t, layout.FullMinHeight-nowPlayingRows, &playback.State{}, &vw).Plain(), "\n")

	assert.Equal(t, "│  ≡ Queue           5 │", rows[6], "an empty queue has no length")
	assert.Equal(t, "│▎ ● a very lo…  1,046 │", rows[10], "the name keeps two cells before the count")
	assert.Equal(t, "│  ● another very lon… │", rows[11])
	assert.Equal(t, "│  ● server 5          │", rows[19], "the last source that fits")
	assert.Equal(t, "│  ⚙ Settings          │", rows[20])
	assert.NotContains(t, strings.Join(rows, "\n"), signin.AddSourceCopy)
}

// TestSidebarColors covers the sidebar's styles from the 120x36 board. They are the surface behind
// it, muted icons, the dim queue length and counts and the status colors of the sources. The
// selected rows take the selection colors with the accent marker and the name in bold.
func TestSidebarColors(t *testing.T) {
	t.Parallel()

	pal := designtest.Palette(t)
	st := designtest.HistoryState()
	vw := designView(t, "albums-120x36-playing.txt")
	rows := strings.Split(sidebarCanvas(t, 30, &st, &vw).Render(), "\n")

	// tests lists a text of the sidebar, the row it is on and the style it should have.
	tests := []struct {
		text  string
		style canvas.Style
		row   int
	}{
		{text: "Library", row: 1, style: pal.Style(theme.TextMuted, theme.Surface, true)},
		{text: "╭", row: 1, style: pal.Style(theme.Border, theme.Surface, false)},
		{text: "♫", row: 2, style: pal.Style(theme.TextMuted, theme.Surface, false)},
		{text: "Artists", row: 2, style: pal.Style(theme.Text, theme.Surface, false)},
		{text: "▎", row: 3, style: pal.Style(theme.Accent, theme.SelectionBg, false)},
		{text: "◉", row: 3, style: pal.Style(theme.SelectionFg, theme.SelectionBg, false)},
		{text: "Albums", row: 3, style: pal.Style(theme.SelectionFg, theme.SelectionBg, true)},
		{text: "◇", row: 5, style: pal.Style(theme.TextMuted, theme.Surface, false)},
		{text: "18", row: 6, style: pal.Style(theme.TextDim, theme.Surface, false)},
		{text: "SOURCES", row: 9, style: pal.Style(theme.TextDim, theme.Surface, true)},
		{text: "Local", row: 10, style: pal.Style(theme.SelectionFg, theme.SelectionBg, true)},
		{text: "●", row: 11, style: pal.Style(theme.TextDim, theme.Surface, false)},
		{text: "●", row: 12, style: pal.Style(theme.Success, theme.Surface, false)},
		{text: "2,104", row: 12, style: pal.Style(theme.TextDim, theme.Surface, false)},
		{text: "sign in", row: 13, style: pal.Style(theme.Warning, theme.Surface, false)},
		{text: "Add source", row: 14, style: pal.Style(theme.TextDim, theme.Surface, false)},
		{text: "⚙", row: 28, style: pal.Style(theme.TextMuted, theme.Surface, false)},
	}

	for _, tt := range tests {
		t.Run(fmt.Sprintf("%s on row %d", tt.text, tt.row), func(t *testing.T) {
			t.Parallel()

			assert.Equal(t, designtest.StyleCode(t, tt.style), designtest.StyleAt(t, rows[tt.row], tt.text))
		})
	}
}
