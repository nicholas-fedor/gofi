// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package tui

import (
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/internal/sources"
	"github.com/nicholas-fedor/gofi/internal/ui/theme"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/canvas"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/designtest"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/layout"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/style"
)

// TestMarkPickers covers the pickers' zones: a wide panel's source picker takes its name and the
// sort picker takes its own, a narrow panel's take the pickers alone, the separator between them
// takes no click, a panel whose sort picker opens nothing marks the source picker alone, and
// menus without a separator are the source picker.
func TestMarkPickers(t *testing.T) {
	t.Parallel()

	pal := designtest.Palette(t)
	area := layout.Rect{Col: 0, Row: 0, Width: 100, Height: 4}
	picker := func(text string) style.Segment { return style.Segment{Style: pal.Text, Text: text} }

	// tests lists each set of menus with whether the sort picker opens the sort menu, and the
	// tag of the zone at each text of the border.
	tests := []struct {
		at    map[string]any
		menus []style.Segment
		sorts bool
	}{
		{
			menus: []style.Segment{
				picker(sourcePrefix), picker("Local ▾"), picker(style.Separator), picker(sortPrefix), picker("Year ▾"),
			},
			sorts: true,
			at: map[string]any{
				"source": sourcePickerZone{}, "Local": sourcePickerZone{}, "·": nil, "sort": sortPickerZone{},
				"Year": sortPickerZone{},
			},
		},
		{
			menus: []style.Segment{picker("Local ▾"), picker(style.Separator), picker("Year ▾")},
			sorts: true,
			at:    map[string]any{"Local": sourcePickerZone{}, "·": nil, "Year": sortPickerZone{}},
		},
		{
			menus: []style.Segment{picker("Local ▾"), picker(style.Separator), picker("Artist ▾")},
			sorts: false,
			at:    map[string]any{"Local": sourcePickerZone{}, "Artist": nil},
		},
		{
			menus: []style.Segment{picker(sourcePrefix), picker("Local ▾")},
			sorts: false,
			at:    map[string]any{"source": sourcePickerZone{}, "Local": sourcePickerZone{}},
		},
	}

	for _, tt := range tests {
		spec := style.Panel{
			Title: "Albums", Count: "", Footer: "", Background: theme.Background, Toolbar: nil, Menus: tt.menus,
			CountCells: 0, Dashes: 0, Focused: true,
		}

		cv := canvas.New(100, 4, pal.Base)
		style.DrawPanel(cv, &area, &spec, pal)

		if tt.sorts {
			markPickers(cv, &area, &spec)
		} else {
			markSourcePicker(cv, &area, &spec)
		}

		top, _, _ := strings.Cut(cv.Plain(), "\n")
		zones := cv.Zones()

		for text, want := range tt.at {
			col := canvas.Width(top[:strings.Index(top, text)])
			zone, _ := zones.At(col, 0)

			assert.Equal(t, want, zone.Tag, "%q in %q", text, top)
		}
	}

	cv := canvas.New(100, 4, pal.Base)
	markPickers(cv, &area, &style.Panel{})
	assert.Empty(t, cv.Zones(), "no menus mark nothing")
}

// TestColumnZones covers the column titles that sort: only the orders the active source offers
// take clicks, so a server offering recently added alone marks none of the narrower panels'
// titles, and the widest panel's Added column lists in recently added.
func TestColumnZones(t *testing.T) {
	t.Parallel()

	r := newMouseRig(t, 120, 36)
	r.clickText(t, "server 1", 0)

	_, header := r.cellOf(t, "Length", 0)
	for col := sidebarWidth; col < 120; col++ {
		_, sorts := r.tagAt(col, header).(columnZone)
		assert.False(t, sorts, "column %d", col)
	}

	wide := newMouseRig(t, 200, 50)
	_, header = wide.cellOf(t, "Added", 0)

	col, _ := wide.cellIn(t, "Added", header, sidebarWidth)
	assert.Equal(t, columnZone{order: sources.SortAdded}, wide.tagAt(col, header))

	asked := len(wide.local.queries)
	wide.click(t, col, header)
	assert.Len(t, wide.local.queries, asked, "the order in use lists nothing again")

	col, _ = wide.cellIn(t, "Genre", header, sidebarWidth)
	assert.Nil(t, wide.tagAt(col, header), "the genre names no order")
}

// TestViewToggleZones covers the List and Grid buttons: each shows its view, and a click on the
// view that already shows changes nothing.
func TestViewToggleZones(t *testing.T) {
	t.Parallel()

	r := newMouseRig(t, 120, 36)

	r.clickText(t, "≡ List", 0)
	assert.False(t, r.m.view.shelf.grid.on)

	r.clickText(t, "▦ Grid", 0)
	r.clickText(t, "▦ Grid", 0)
	assert.True(t, r.m.view.shelf.grid.on)

	r.clickText(t, "≡ List", 0)
	assert.False(t, r.m.view.shelf.grid.on)
}

// TestOtherPickers covers the source pickers of the Artists and Tracks views, which open the
// source menu, and the Tracks view's sort, which opens nothing.
func TestOtherPickers(t *testing.T) {
	t.Parallel()

	r := rigOver(t, 120, 36, designtest.ArtistsBoard(), nil)

	r.clickText(t, "♫ Artists", 0)
	r.clickText(t, "Local ▾", 0)
	assert.True(t, r.m.view.menu.open, "the Artists view's picker")

	tracks := rigOver(t, 120, 36, &designtest.TracksBrowser{
		Browser: listingBrowser("local", 30, 30), Err: nil, Listing: designtest.BoardTracks(), Queries: nil,
		Total: designtest.TracksTotal,
	}, nil)

	tracks.clickText(t, "♪ Tracks", 0)
	require.Equal(t, tabTracks, tracks.m.view.tab)

	col, row := tracks.cellOf(t, trackSortLabel+style.MenuArrow, 0)
	tracks.click(t, col, row)
	assert.False(t, tracks.m.view.sort.open, "the Tracks view's sort opens nothing")

	tracks.clickText(t, "Local ▾", 0)
	assert.True(t, tracks.m.view.menu.open, "the Tracks view's picker")
}
