// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package tui

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/internal/sources"
	"github.com/nicholas-fedor/gofi/internal/ui/theme"
)

// TestAlbumsPanel covers the toolbar naming the listed source before the sort order, with the
// separator between them in the pickers' muted color as the boards show it, the count and
// counter reading the source's total, and the count keeping its cells for the toolbar.
func TestAlbumsPanel(t *testing.T) {
	t.Parallel()

	pal := gofiPalette(t)
	vw := designView(t, "albums-80x24-rows-loading.txt")
	spec := albumsPanel(&vw, &vw.shelf, compactMinWidth, 94, 13, pal)

	require.Len(t, spec.menus, 3)
	assert.Equal(t, "Navidrome ▾", spec.menus[0].text)
	assert.Equal(t, " · ", spec.menus[1].text)
	assert.Equal(t, pal.style(theme.TextMuted, theme.Background, false), spec.menus[1].style)
	assert.Equal(t, "Recently added ▾", spec.menus[2].text)
	assert.Equal(t, "2,104", spec.count)
	assert.Equal(t, "95–107 of 2,104", spec.footer)
	assert.Equal(t, albumCountCells, spec.countCells)
}

// TestWideAlbumsPanel covers the Albums panel of the full layout's main panel, as the 120x36
// board shows it: both pickers named, the toolbar one dash from the count, and the source menu
// hanging under the source's name rather than the picker's.
func TestWideAlbumsPanel(t *testing.T) {
	t.Parallel()

	vw := designView(t, "albums-120x36-playing.txt")
	area := rect{col: sidebarWidth, row: fullTop, width: fullMinWidth - sidebarWidth, height: panelHeight(36)}
	spec := albumsPanel(&vw, &vw.shelf, area.width, 0, listRows(36), gofiPalette(t))

	texts := make([]string, 0, len(spec.menus))
	for _, seg := range spec.menus {
		texts = append(texts, seg.text)
	}

	assert.Equal(t, []string{"source ", "Local ▾", " · ", "sort ", "Recently added ▾"}, texts)
	assert.Equal(t, wideDashes, spec.dashes)
	assert.Equal(t, 79, menusCol(&area, spec.menus))
	assert.Equal(t, 86, sourcePickerCol(&area, &spec))

	narrow := albumsPanel(&vw, &vw.shelf, area.width-1, 0, listRows(36), gofiPalette(t))
	require.Len(t, narrow.menus, 3, "a panel narrower than the full layout's names no picker")
	assert.Equal(t, narrowDashes, narrow.dashes)
}

// TestSortPicker covers the sort picker naming the order in use, year for an artist's albums and
// recently added for an order the source does not offer, and the column of its text, which the
// sort menu boards hang the menu from: column 101 at 120x36, past the picker's name, and column 61
// at 80x24.
func TestSortPicker(t *testing.T) {
	t.Parallel()

	pal := gofiPalette(t)
	wide := designView(t, "albums-120x36-sort-menu.txt")
	area := rect{col: sidebarWidth, row: fullTop, width: fullMinWidth - sidebarWidth, height: panelHeight(36)}
	spec := albumsPanel(&wide, &wide.shelf, area.width, 0, listRows(36), pal)

	assert.Equal(t, "sort ", spec.menus[3].text)
	assert.Equal(t, 101, sortPickerCol(&area, &spec))

	compact := designView(t, "albums-80x24-sort-menu.txt")
	narrow := rect{col: 0, row: compactTop, width: compactMinWidth, height: panelHeight(24)}
	spec = albumsPanel(&compact, &compact.shelf, narrow.width, 0, listRows(24), pal)

	assert.Equal(t, 61, sortPickerCol(&narrow, &spec))

	compact.artist = artistFilter{ref: boardArtist, name: boardArtist}
	assert.Equal(t, "Year ▾", albumsPanel(&compact, &compact.shelf, narrow.width, 0, listRows(24), pal).menus[2].text)

	compact.artist, compact.sort.all = artistFilter{ref: "", name: ""}, sources.SortRandom
	assert.Equal(t, "Recently added ▾", albumsPanel(&compact, &compact.shelf, narrow.width, 0, listRows(24), pal).menus[2].text,
		"the local files offer no random order")
}
