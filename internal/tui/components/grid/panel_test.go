// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package grid

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/internal/tui/designtest"
	"github.com/nicholas-fedor/gofi/internal/tui/designtest/library"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/style"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/theme"
)

// TestPanel covers the borders of a panel that lists album rows:
//   - the title and the count, and the room the count keeps.
//   - the pickers it is given.
//   - the List and Grid buttons, with the one that shows active.
//   - the range of the rows in view.
//   - the toolbar a cell closer to the count in a wide panel.
func TestPanel(t *testing.T) {
	t.Parallel()

	pal := designtest.Palette(t)
	win := listOf(pagerOf(library.RowsLoadingAlbums(), library.RowsLoadingTotal))

	for _, msg := range run(win.Load(t.Context(), testGen)) {
		win.Land(&msg.PageMsg, testGen)
	}

	menus := []style.Segment{{Style: pal.Base, Text: "source Navidrome ▾"}}
	head := Head{Title: "Albums", Menus: menus, CountCells: 6, Grid: false}
	spec := Panel(&head, win, compactWidth, 94, 13, pal)

	assert.Equal(t, "Albums", spec.Title)
	assert.Equal(t, "2,104", spec.Count)
	assert.Equal(t, "95–107 of 2,104", spec.Footer)
	assert.Equal(t, 6, spec.CountCells)
	assert.Equal(t, menus, spec.Menus)
	assert.Equal(t, narrowDashes, spec.Dashes)
	require.Len(t, spec.Toolbar, 2)
	assert.Equal(t, " "+listIcon+" List ", spec.Toolbar[0].Text)
	assert.Equal(t, pal.Style(theme.AccentFg, theme.Accent, true), spec.Toolbar[0].Style)
	assert.Equal(t, pal.Style(theme.TextMuted, theme.SurfaceAlt, false), spec.Toolbar[1].Style)

	head.Grid = true
	spec = Panel(&head, win, fullWidth, 0, 10, pal)

	assert.Equal(t, wideDashes, spec.Dashes)
	assert.Equal(t, pal.Style(theme.TextMuted, theme.SurfaceAlt, false), spec.Toolbar[0].Style)
	assert.Equal(t, pal.Style(theme.AccentFg, theme.Accent, true), spec.Toolbar[1].Style)
}
