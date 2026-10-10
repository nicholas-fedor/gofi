// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package tui

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/internal/ui/theme"
)

// TestAlbumsPanel covers the toolbar naming the listed source before the sort order, with the
// separator between them in the pickers' muted color as the boards show it, the count and
// counter reading the source's total, and the count keeping its cells for the toolbar.
func TestAlbumsPanel(t *testing.T) {
	t.Parallel()

	pal := gofiPalette(t)
	vw := designView(t, "albums-80x24-rows-loading.txt")
	spec := albumsPanel(&vw, compactMinWidth, 94, 13, pal)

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
	spec := albumsPanel(&vw, area.width, 0, listRows(36), gofiPalette(t))

	texts := make([]string, 0, len(spec.menus))
	for _, seg := range spec.menus {
		texts = append(texts, seg.text)
	}

	assert.Equal(t, []string{"source ", "Local ▾", " · ", "sort ", "Recently added ▾"}, texts)
	assert.Equal(t, wideDashes, spec.dashes)
	assert.Equal(t, 79, menusCol(&area, spec.menus))
	assert.Equal(t, 86, sourcePickerCol(&area, &spec))

	narrow := albumsPanel(&vw, area.width-1, 0, listRows(36), gofiPalette(t))
	require.Len(t, narrow.menus, 3, "a panel narrower than the full layout's names no picker")
	assert.Equal(t, narrowDashes, narrow.dashes)
}
