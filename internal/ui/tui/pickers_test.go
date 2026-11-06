// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package tui

import (
	"testing"

	"github.com/stretchr/testify/assert"

	"github.com/nicholas-fedor/gofi/internal/ui/theme"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/canvas"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/designtest"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/layout"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/style"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/widget/menu"
)

// TestSourcePickerCol covers the source menu hanging under the source's name rather than the
// picker's in the full layout's main panel, as the 120x36 Albums board shows it.
func TestSourcePickerCol(t *testing.T) {
	t.Parallel()

	pal := designtest.Palette(t)
	vw := view{}
	area := layout.Rect{Col: layout.SidebarWidth, Row: fullTop, Width: layout.FullMinWidth - layout.SidebarWidth, Height: panelHeight(36)}
	spec := style.Panel{Menus: vw.bar().Segments(localName, "Recently added", area.Width, pal)}

	assert.Equal(t, 79, style.MenusCol(&area, spec.Menus))
	assert.Equal(t, 86, menu.SourceCol(&area, spec.Menus))
	assert.Equal(t, style.MenusCol(&area, nil), menu.SourceCol(&area, nil), "no picker, no arrow")
}

// TestBar covers the TUI's source menu as the bar of pickers it draws as. The source picker takes
// the accent while the menu is open, and the pickers' muted color otherwise.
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
	assert.Equal(t, 2, (&view{menu: sourceMenu{entries: nil, cursor: 2, open: true}}).bar().Cursor())
}
