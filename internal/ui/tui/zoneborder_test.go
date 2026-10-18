// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package tui

import (
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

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

// TestPlaylistToggleZones covers the List and Grid buttons of the Playlists panel: each shows its
// view, and a click on the view that already shows changes nothing.
func TestPlaylistToggleZones(t *testing.T) {
	t.Parallel()

	m, _ := playlistsModel(t, newFakePlaylists())
	pressAndLoad(t, m, tabPress(tabPlaylists))

	assert.Nil(t, playlistToggleZone{grid: false}.click(m), "the list shows already")
	assert.False(t, m.view.lists.grid.On())

	drain(t, m, playlistToggleZone{grid: true}.click(m))
	assert.True(t, m.view.lists.grid.On())
	assert.Nil(t, playlistToggleZone{grid: true}.click(m), "the grid shows already")

	drain(t, m, playlistToggleZone{grid: false}.click(m))
	assert.False(t, m.view.lists.grid.On())
}
