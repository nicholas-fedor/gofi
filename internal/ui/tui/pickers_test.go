// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package tui

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/internal/media"
	"github.com/nicholas-fedor/gofi/internal/ui/theme"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/canvas"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/designtest"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/layout"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/style"
	albumsview "github.com/nicholas-fedor/gofi/internal/ui/tui/view/albums"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/widget/menu"
)

// menuTexts returns the texts of a panel's pickers.
func menuTexts(menus []style.Segment) []string {
	texts := make([]string, 0, len(menus))
	for _, seg := range menus {
		texts = append(texts, seg.Text)
	}

	return texts
}

// TestListMenus covers the pickers of the Albums panel. The listed source comes before the order,
// with the separator between them in the pickers' muted color as the boards show it. The full
// layout's main panel names both pickers, and a narrower panel names neither.
func TestListMenus(t *testing.T) {
	t.Parallel()

	pal := designtest.Palette(t)
	vw := designView(t, "albums-80x24-rows-loading.txt")

	narrow := albumsMenus(&vw, layout.CompactMinWidth, pal)
	require.Len(t, narrow, 3)
	assert.Equal(t, []string{"Navidrome ▾", " · ", "Recently added ▾"}, menuTexts(narrow))
	assert.Equal(t, pal.Style(theme.TextMuted, theme.Background, false), narrow[1].Style)

	wide := albumsMenus(&vw, layout.FullMinWidth-layout.SidebarWidth, pal)
	assert.Equal(t, []string{"source ", "Navidrome ▾", " · ", "sort ", "Recently added ▾"}, menuTexts(wide))
	assert.Equal(t, pal.Style(theme.TextDim, theme.Background, false), wide[0].Style)
	assert.Len(t, albumsMenus(&vw, layout.FullMinWidth-layout.SidebarWidth-1, pal), 3,
		"a panel narrower than the full layout's names no picker")
}

// TestSourcePickerCol covers the source menu hanging under the source's name rather than the
// picker's in the full layout's main panel, as the 120x36 board shows it.
func TestSourcePickerCol(t *testing.T) {
	t.Parallel()

	pal := designtest.Palette(t)
	vw := designView(t, "albums-120x36-playing.txt")
	area := layout.Rect{Col: layout.SidebarWidth, Row: fullTop, Width: layout.FullMinWidth - layout.SidebarWidth, Height: panelHeight(36)}
	spec := style.Panel{Menus: albumsMenus(&vw, area.Width, pal)}

	assert.Equal(t, 79, style.MenusCol(&area, spec.Menus))
	assert.Equal(t, 86, menu.SourceCol(&area, spec.Menus))
	assert.Equal(t, style.MenusCol(&area, nil), menu.SourceCol(&area, nil), "no picker, no arrow")
}

// TestSortPicker covers the sort picker naming the order in use. It names year for an artist's
// albums and recently added for an order the source does not offer. It also covers the column of
// the picker's text, which the sort menu boards hang the menu from. That is column 101 at 120x36,
// past the picker's name, and column 61 at 80x24.
func TestSortPicker(t *testing.T) {
	t.Parallel()

	pal := designtest.Palette(t)
	wide := designView(t, "albums-120x36-sort-menu.txt")
	area := layout.Rect{Col: layout.SidebarWidth, Row: fullTop, Width: layout.FullMinWidth - layout.SidebarWidth, Height: panelHeight(36)}
	spec := style.Panel{Menus: albumsMenus(&wide, area.Width, pal)}

	assert.Equal(t, "sort ", spec.Menus[3].Text)
	assert.Equal(t, 101, menu.SortCol(&area, spec.Menus))

	compact := designView(t, "albums-80x24-sort-menu.txt")
	narrow := layout.Rect{Col: 0, Row: compactTop, Width: layout.CompactMinWidth, Height: panelHeight(24)}
	spec = style.Panel{Menus: albumsMenus(&compact, narrow.Width, pal)}

	assert.Equal(t, 61, menu.SortCol(&narrow, spec.Menus))

	compact.albums.Filter(albumsview.Artist{Ref: designtest.AlbumsArtist, Name: designtest.AlbumsArtist})
	assert.Equal(t, "Year ▾", albumsMenus(&compact, narrow.Width, pal)[2].Text)

	compact.albums.Filter(albumsview.Artist{Ref: "", Name: ""})
	compact.albums.SortBy(media.SortRandom)
	assert.Equal(t, "Recently added ▾", albumsMenus(&compact, narrow.Width, pal)[2].Text,
		"the local files offer no random order")
}

// TestBar covers the TUI's source and sort menus as the bar of pickers they draw as. The picker
// of the open menu takes the accent, and the rest takes the pickers' muted color.
func TestBar(t *testing.T) {
	t.Parallel()

	pal := designtest.Palette(t)
	muted, accent := pal.Style(theme.TextMuted, theme.Background, false), pal.Style(theme.Accent, theme.Background, false)

	// styles returns the styles of the source and the sort picker of vw's bar.
	styles := func(vw *view) []canvas.Style {
		segs := vw.bar().Segments(localName, "Year", layout.CompactMinWidth, pal)

		return []canvas.Style{segs[0].Style, segs[2].Style}
	}

	assert.Equal(t, []canvas.Style{muted, muted}, styles(&view{}))
	assert.Equal(t, []canvas.Style{accent, muted}, styles(&view{menu: sourceMenu{entries: nil, cursor: 0, open: true}}))
	assert.Equal(t, []canvas.Style{muted, accent}, styles(&view{sort: sortMenu{cursor: 1, open: true}}))
	assert.Equal(t, 1, (&view{sort: sortMenu{cursor: 1, open: true}}).bar().Cursor())
}

// TestDrawListMenus covers the menu open over the Albums or the Playlists panel: the source menu,
// the sort menu with the entries it is given, or none.
func TestDrawListMenus(t *testing.T) {
	t.Parallel()

	pal := designtest.Palette(t)
	vw := designView(t, "albums-120x36-playing.txt")
	area := mainPanelRect(layout.FullMinWidth, 36)
	spec := style.Panel{Menus: albumsMenus(&vw, area.Width, pal)}

	draw := func() string {
		cv := canvas.New(layout.FullMinWidth, 36, pal.Base)
		drawListMenus(cv, &area, &spec, []string{"Recently added", "Year"}, &vw, pal)

		return cv.Plain()
	}

	assert.NotContains(t, draw(), "Year", "no menu is open")

	vw.sort.open = true
	assert.Contains(t, draw(), "Year")

	vw.sort.open = false
	vw.menu = sourceMenu{entries: designMenu(), cursor: 0, open: true}
	assert.Contains(t, draw(), "Jellyfin")
}
