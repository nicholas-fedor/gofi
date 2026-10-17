// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package tui

import (
	"regexp"
	"testing"

	tea "charm.land/bubbletea/v2"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/internal/sources"
	"github.com/nicholas-fedor/gofi/internal/ui/theme"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/designtest"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/layout"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/style"
)

// TestAlbumsPanel covers the toolbar naming the listed source before the sort order, with the
// separator between them in the pickers' muted color as the boards show it, the count and
// counter reading the source's total, and the count keeping its cells for the toolbar.
func TestAlbumsPanel(t *testing.T) {
	t.Parallel()

	pal := designtest.Palette(t)
	vw := designView(t, "albums-80x24-rows-loading.txt")
	spec := albumsPanel(&vw, &vw.shelf, layout.CompactMinWidth, 94, 13, pal)

	require.Len(t, spec.Menus, 3)
	assert.Equal(t, "Navidrome ▾", spec.Menus[0].Text)
	assert.Equal(t, " · ", spec.Menus[1].Text)
	assert.Equal(t, pal.Style(theme.TextMuted, theme.Background, false), spec.Menus[1].Style)
	assert.Equal(t, "Recently added ▾", spec.Menus[2].Text)
	assert.Equal(t, "2,104", spec.Count)
	assert.Equal(t, "95–107 of 2,104", spec.Footer)
	assert.Equal(t, albumCountCells, spec.CountCells)
}

// TestWideAlbumsPanel covers the Albums panel of the full layout's main panel, as the 120x36
// board shows it: both pickers named, the toolbar one dash from the count, and the source menu
// hanging under the source's name rather than the picker's.
func TestWideAlbumsPanel(t *testing.T) {
	t.Parallel()

	vw := designView(t, "albums-120x36-playing.txt")
	area := layout.Rect{Col: sidebarWidth, Row: fullTop, Width: layout.FullMinWidth - sidebarWidth, Height: panelHeight(36)}
	spec := albumsPanel(&vw, &vw.shelf, area.Width, 0, listRows(36), designtest.Palette(t))

	texts := make([]string, 0, len(spec.Menus))
	for _, seg := range spec.Menus {
		texts = append(texts, seg.Text)
	}

	assert.Equal(t, []string{"source ", "Local ▾", " · ", "sort ", "Recently added ▾"}, texts)
	assert.Equal(t, wideDashes, spec.Dashes)
	assert.Equal(t, 79, style.MenusCol(&area, spec.Menus))
	assert.Equal(t, 86, sourcePickerCol(&area, &spec))

	narrow := albumsPanel(&vw, &vw.shelf, area.Width-1, 0, listRows(36), designtest.Palette(t))
	require.Len(t, narrow.Menus, 3, "a panel narrower than the full layout's names no picker")
	assert.Equal(t, narrowDashes, narrow.Dashes)
}

// TestSortPicker covers the sort picker naming the order in use, year for an artist's albums and
// recently added for an order the source does not offer, and the column of its text, which the
// sort menu boards hang the menu from: column 101 at 120x36, past the picker's name, and column 61
// at 80x24.
func TestSortPicker(t *testing.T) {
	t.Parallel()

	pal := designtest.Palette(t)
	wide := designView(t, "albums-120x36-sort-menu.txt")
	area := layout.Rect{Col: sidebarWidth, Row: fullTop, Width: layout.FullMinWidth - sidebarWidth, Height: panelHeight(36)}
	spec := albumsPanel(&wide, &wide.shelf, area.Width, 0, listRows(36), pal)

	assert.Equal(t, "sort ", spec.Menus[3].Text)
	assert.Equal(t, 101, sortPickerCol(&area, &spec))

	compact := designView(t, "albums-80x24-sort-menu.txt")
	narrow := layout.Rect{Col: 0, Row: compactTop, Width: layout.CompactMinWidth, Height: panelHeight(24)}
	spec = albumsPanel(&compact, &compact.shelf, narrow.Width, 0, listRows(24), pal)

	assert.Equal(t, 61, sortPickerCol(&narrow, &spec))

	compact.artist = artistFilter{ref: boardArtist, name: boardArtist}
	assert.Equal(t, "Year ▾", albumsPanel(&compact, &compact.shelf, narrow.Width, 0, listRows(24), pal).Menus[2].Text)

	compact.artist, compact.sort.all = artistFilter{ref: "", name: ""}, sources.SortRandom
	assert.Equal(t, "Recently added ▾", albumsPanel(&compact, &compact.shelf, narrow.Width, 0, listRows(24), pal).Menus[2].Text,
		"the local files offer no random order")
}

// TestListsShowEveryRowAfterGrowing covers the Albums list and grid after the window shrank and
// grew again, through the mini layout too: each shows as many rows as fit, with no blank rows
// below its last row.
func TestListsShowEveryRowAfterGrowing(t *testing.T) {
	t.Parallel()

	m, _ := tabsModel(t, 80, 24, listingBrowser("local", 26, 26))
	pressAndLoad(t, m, keyCode(tea.KeyEnd))

	span := regexp.MustCompile(`\d+–\d+ of \d+`)

	// sizes lists the window sizes in turn, with the rows of the list each shows, or "" for the
	// mini layout, which shows no list.
	sizes := []struct {
		// width and height are the window size.
		width, height int
		// want is the footer's span of rows.
		want string
	}{
		{width: 120, height: 36, want: "2–26 of 26"},
		{width: 60, height: 12, want: ""},
		{width: 120, height: 36, want: "2–26 of 26"},
		{width: 80, height: 24, want: "14–26 of 26"},
		{width: 200, height: 50, want: "1–26 of 26"},
		{width: 80, height: 24, want: "14–26 of 26"},
		{width: 200, height: 50, want: "1–26 of 26"},
	}

	for _, size := range sizes {
		_, cmd := m.Update(tea.WindowSizeMsg{Width: size.width, Height: size.height})
		drain(t, m, cmd)

		assert.Equal(t, size.want, span.FindString(plainFrame(m)), "%dx%d", size.width, size.height)
	}

	pressAndLoad(t, m, keyRune('v'))
	require.True(t, m.view.shelf.grid.on)

	_, cmd := m.Update(tea.WindowSizeMsg{Width: 80, Height: 24})
	drain(t, m, cmd)
	_, cmd = m.Update(tea.WindowSizeMsg{Width: 200, Height: 50})
	drain(t, m, cmd)

	// The grid at 200x50 shows three of its four card rows, seven cards to a row, so the cursor on
	// the last card scrolls by one row, not to the cursor's own row.
	assert.Equal(t, "8–26 of 26", span.FindString(plainFrame(m)), "the grid that grew fills its rows")
}
