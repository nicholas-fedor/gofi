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
)

// TestToolbarCol covers the column the toolbar starts at, which the drawn border agrees with: in a
// panel whose count keeps free cells, one whose count fills them, and one without a count.
func TestToolbarCol(t *testing.T) {
	t.Parallel()

	pal := gofiPalette(t)
	area := rect{col: 3, row: 0, width: 90, height: 4}
	toolbar := []segment{
		{style: pal.text, text: " " + listIcon + " List "}, {style: pal.text, text: " " + gridIcon + " Grid "},
	}

	for _, count := range []string{"", "12", "1,046", "123,456"} {
		spec := panelSpec{
			title: "Albums", count: count, footer: "", background: theme.Background, toolbar: toolbar, menus: nil,
			countCells: albumCountCells, dashes: narrowDashes, focused: true,
		}

		cv := canvas.New(100, 4, pal.base)
		drawPanel(cv, &area, &spec, pal)

		top := []rune(strings.Split(cv.Plain(), "\n")[0])
		assert.Equal(t, toolbar[0].text+toolbar[1].text,
			string(top[toolbarCol(&area, &spec):toolbarCol(&area, &spec)+16]), "count %q", count)
	}
}

// TestMarkPickers covers the pickers' zones: a wide panel's source picker takes its name and the
// sort picker takes its own, a narrow panel's take the pickers alone, the separator between them
// takes no click, a panel whose sort picker opens nothing marks the source picker alone, and
// menus without a separator are the source picker.
func TestMarkPickers(t *testing.T) {
	t.Parallel()

	pal := gofiPalette(t)
	area := rect{col: 0, row: 0, width: 100, height: 4}
	picker := func(text string) segment { return segment{style: pal.text, text: text} }

	// tests lists each set of menus with whether the sort picker opens the sort menu, and the
	// tag of the zone at each text of the border.
	tests := []struct {
		at    map[string]any
		menus []segment
		sorts bool
	}{
		{
			menus: []segment{
				picker(sourcePrefix), picker("Local ▾"), picker(separator), picker(sortPrefix), picker("Year ▾"),
			},
			sorts: true,
			at: map[string]any{
				"source": sourcePickerZone{}, "Local": sourcePickerZone{}, "·": nil, "sort": sortPickerZone{},
				"Year": sortPickerZone{},
			},
		},
		{
			menus: []segment{picker("Local ▾"), picker(separator), picker("Year ▾")},
			sorts: true,
			at:    map[string]any{"Local": sourcePickerZone{}, "·": nil, "Year": sortPickerZone{}},
		},
		{
			menus: []segment{picker("Local ▾"), picker(separator), picker("Artist ▾")},
			sorts: false,
			at:    map[string]any{"Local": sourcePickerZone{}, "Artist": nil},
		},
		{
			menus: []segment{picker(sourcePrefix), picker("Local ▾")},
			sorts: false,
			at:    map[string]any{"source": sourcePickerZone{}, "Local": sourcePickerZone{}},
		},
	}

	for _, tt := range tests {
		spec := panelSpec{
			title: "Albums", count: "", footer: "", background: theme.Background, toolbar: nil, menus: tt.menus,
			countCells: 0, dashes: 0, focused: true,
		}

		cv := canvas.New(100, 4, pal.base)
		drawPanel(cv, &area, &spec, pal)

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

	cv := canvas.New(100, 4, pal.base)
	markPickers(cv, &area, &panelSpec{})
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

	r := rigOver(t, 120, 36, artistsBoardBrowser(), nil)

	r.clickText(t, "♫ Artists", 0)
	r.clickText(t, "Local ▾", 0)
	assert.True(t, r.m.view.menu.open, "the Artists view's picker")

	tracks := rigOver(t, 120, 36, &fakeTracks{
		Browser: listingBrowser("local", 30, 30), err: nil, listing: boardTracks(), queries: nil,
		total: boardTrackTotal,
	}, nil)

	tracks.clickText(t, "♪ Tracks", 0)
	require.Equal(t, tabTracks, tracks.m.view.tab)

	col, row := tracks.cellOf(t, trackSortLabel+menuArrow, 0)
	tracks.click(t, col, row)
	assert.False(t, tracks.m.view.sort.open, "the Tracks view's sort opens nothing")

	tracks.clickText(t, "Local ▾", 0)
	assert.True(t, tracks.m.view.menu.open, "the Tracks view's picker")
}
