// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package tui

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/internal/sources"
	"github.com/nicholas-fedor/gofi/internal/ui/theme"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/layout"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/style"
)

// TestAlbumsPanel covers the toolbar naming the listed source before the sort order, with the
// separator between them in the pickers' muted color as the boards show it, the count and
// counter reading the source's total, and the count keeping its cells for the toolbar.
func TestAlbumsPanel(t *testing.T) {
	t.Parallel()

	pal := gofiPalette(t)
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
	spec := albumsPanel(&vw, &vw.shelf, area.Width, 0, listRows(36), gofiPalette(t))

	texts := make([]string, 0, len(spec.Menus))
	for _, seg := range spec.Menus {
		texts = append(texts, seg.Text)
	}

	assert.Equal(t, []string{"source ", "Local ▾", " · ", "sort ", "Recently added ▾"}, texts)
	assert.Equal(t, wideDashes, spec.Dashes)
	assert.Equal(t, 79, style.MenusCol(&area, spec.Menus))
	assert.Equal(t, 86, sourcePickerCol(&area, &spec))

	narrow := albumsPanel(&vw, &vw.shelf, area.Width-1, 0, listRows(36), gofiPalette(t))
	require.Len(t, narrow.Menus, 3, "a panel narrower than the full layout's names no picker")
	assert.Equal(t, narrowDashes, narrow.Dashes)
}

// TestSortPicker covers the sort picker naming the order in use, year for an artist's albums and
// recently added for an order the source does not offer, and the column of its text, which the
// sort menu boards hang the menu from: column 101 at 120x36, past the picker's name, and column 61
// at 80x24.
func TestSortPicker(t *testing.T) {
	t.Parallel()

	pal := gofiPalette(t)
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
