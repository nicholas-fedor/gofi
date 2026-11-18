// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package menu

import (
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/internal/tui/foundations/canvas"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/keymap"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/layout"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/style"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/theme"
)

// texts returns the texts of a panel's pickers.
func texts(menus []style.Segment) []string {
	all := make([]string, 0, len(menus))
	for _, seg := range menus {
		all = append(all, seg.Text)
	}

	return all
}

// TestBarKey covers the keys of an open menu:
//   - the list keys move the cursor, kept within the entries.
//   - enter closes the menu and chooses the entry under the cursor, or none past the entries.
//   - esc closes the menu, as the open menu's own key does. The other menu's key does nothing.
//   - the quit keys are left to the caller, and every other key does nothing.
func TestBarKey(t *testing.T) {
	t.Parallel()

	// tests lists the menu open, the keys pressed, and what the last one leaves.
	tests := []struct {
		name   string
		keys   []string
		open   Which
		menu   Which
		at     int
		cursor int
		took   bool
	}{
		{name: "down", open: SourcePicker, keys: []string{keymap.Down, keymap.ListDown}, menu: SourcePicker, at: -1, cursor: 2, took: true},
		{name: "kept within", open: SortPicker, keys: []string{keymap.Down, keymap.Down, keymap.Down, keymap.Down}, menu: SortPicker, at: -1, cursor: 2, took: true},
		{name: "up at the top", open: SourcePicker, keys: []string{keymap.Up, keymap.ListUp}, menu: SourcePicker, at: -1, cursor: 0, took: true},
		{name: "enter", open: SortPicker, keys: []string{keymap.Down, keymap.Enter}, menu: None, at: 1, cursor: 1, took: true},
		{name: "esc", open: SourcePicker, keys: []string{keymap.Esc}, menu: None, at: -1, cursor: 0, took: true},
		{name: "own key", open: SourcePicker, keys: []string{keymap.SourceMenu}, menu: None, at: -1, cursor: 0, took: true},
		{name: "sort's own key", open: SortPicker, keys: []string{keymap.SortMenu}, menu: None, at: -1, cursor: 0, took: true},
		{name: "other key", open: SourcePicker, keys: []string{keymap.SortMenu}, menu: SourcePicker, at: -1, cursor: 0, took: true},
		{name: "quit", open: SourcePicker, keys: []string{keymap.Close}, menu: SourcePicker, at: -1, cursor: 0, took: false},
		{name: "space", open: SortPicker, keys: []string{keymap.Space}, menu: SortPicker, at: -1, cursor: 0, took: true},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			var (
				bar  Bar
				at   int
				took bool
			)

			bar.Open(tt.open, 0)

			for _, key := range tt.keys {
				at, took = bar.Key(key, 3)
			}

			assert.Equal(t, tt.at, at)
			assert.Equal(t, tt.took, took)
			assert.Equal(t, tt.menu, bar.Showing())
			assert.Equal(t, tt.cursor, bar.Cursor())
		})
	}

	var bar Bar

	bar.Open(SourcePicker, 4)
	at, took := bar.Key(keymap.Enter, 3)
	assert.Equal(t, -1, at, "a cursor past the entries chooses none")
	assert.True(t, took)
	assert.Equal(t, None, bar.Showing())
}

// TestBarOpen covers opening and closing a menu. A cursor before the first entry starts on it, and
// a click's entry takes the cursor.
func TestBarOpen(t *testing.T) {
	t.Parallel()

	var bar Bar

	assert.Equal(t, None, bar.Showing())

	bar.Open(SortPicker, -1)
	assert.Equal(t, SortPicker, bar.Showing())
	assert.Equal(t, 0, bar.Cursor())

	bar.Point(2)
	assert.Equal(t, 2, bar.Cursor())

	bar.Open(SourcePicker, 1)
	assert.Equal(t, SourcePicker, bar.Showing(), "one menu shows at a time")

	bar.Close()
	assert.Equal(t, None, bar.Showing())
}

// TestBarSegments covers the pickers in a panel's top border. The source picker comes first, then
// the separator and the sort picker. A wide panel labels both, and a panel with the source picker
// alone shows no separator. The open menu's picker takes the accent.
func TestBarSegments(t *testing.T) {
	t.Parallel()

	pal := gofiPalette(t)
	wide := layout.FullMinWidth - layout.SidebarWidth

	var bar Bar

	assert.Equal(t, []string{"Local ▾", " · ", "Year ▾"}, texts(bar.Segments("Local", "Year", layout.CompactMinWidth, pal)))
	assert.Equal(t, []string{"source ", "Local ▾", " · ", "sort ", "Year ▾"}, texts(bar.Segments("Local", "Year", wide, pal)))
	assert.Equal(t, []string{"Local ▾"}, texts(bar.Segments("Local", "", layout.CompactMinWidth, pal)))
	assert.Equal(t, []string{"source ", "Local ▾"}, texts(bar.Segments("Local", "", wide, pal)))

	muted, accent := pal.Style(theme.TextMuted, theme.Background, false), pal.Style(theme.Accent, theme.Background, false)
	label := pal.Style(theme.TextDim, theme.Background, false)

	segs := bar.Segments("Local", "Year", wide, pal)
	assert.Equal(t, []canvas.Style{label, muted, muted, label, muted}, styles(segs))

	bar.Open(SortPicker, 0)
	assert.Equal(t, accent, bar.Segments("Local", "Year", wide, pal)[4].Style)

	bar.Open(SourcePicker, 0)
	assert.Equal(t, accent, bar.Segments("Local", "Year", wide, pal)[1].Style)
}

// styles returns the styles of a panel's pickers.
func styles(menus []style.Segment) []canvas.Style {
	all := make([]canvas.Style, 0, len(menus))
	for _, seg := range menus {
		all = append(all, seg.Style)
	}

	return all
}

// TestBarZones covers where the pickers sit in a panel's top border and the zones that mark
// them. The source picker runs to the separator and the sort picker from after it. Menus without a
// separator are the source picker whole. The source menu's names start 6 cells before the
// source picker's arrow, and the sort menu's under the sort picker's text.
func TestBarZones(t *testing.T) {
	t.Parallel()

	pal := gofiPalette(t)
	area := layout.Rect{Col: 0, Row: 0, Width: 60, Height: 4}

	var bar Bar

	menus := bar.Segments("Local", "Year", layout.CompactMinWidth, pal)
	spec := style.Panel{
		Title: "Tracks", Count: "", Footer: "", Background: theme.Background, Toolbar: nil, Menus: menus,
		CountCells: 0, Dashes: 0, Focused: true,
	}
	cv := canvas.New(area.Width, area.Height, pal.Base)
	style.DrawPanel(cv, &area, &spec, pal)
	MarkPickers(cv, &area, menus)

	top, _, _ := strings.Cut(cv.Plain(), "\n")
	at := func(text string) any {
		zone, _ := cv.Zones().At(canvas.Width(top[:strings.Index(top, text)]), 0)

		return zone.Tag
	}

	assert.Equal(t, PickerZone{Menu: SourcePicker}, at("Local"))
	assert.Equal(t, PickerZone{Menu: SortPicker}, at("Year"))
	assert.Nil(t, at("·"))

	source, order := Spans(&area, menus)
	assert.Equal(t, style.MenusCol(&area, menus), source.Col)
	assert.Equal(t, SortCol(&area, menus), order.Col)
	assert.Equal(t, source.Col+canvas.Width("Local ▾")-1-6, SourceCol(&area, menus))
	assert.Equal(t, style.MenusCol(&area, nil), SourceCol(&area, nil), "no picker, no arrow")

	alone := canvas.New(area.Width, area.Height, pal.Base)
	MarkSourcePicker(alone, &area, menus)
	zone, _ := alone.Zones().At(order.Col, 0)
	assert.Nil(t, zone.Tag, "the sort picker takes no click")

	whole, none := Spans(&area, bar.Segments("Local", "", layout.CompactMinWidth, pal))
	assert.Equal(t, canvas.Width("Local ▾"), whole.Width)
	assert.Equal(t, layout.Rect{}, none)
}

// TestBarDraw covers the open menu over a panel: the source menu with its marks and labels under
// the source picker, and the sort menu with its rule under the sort picker. Each entry takes the
// clicks on it, and the box those between them. No menu draws nothing.
func TestBarDraw(t *testing.T) {
	t.Parallel()

	pal := gofiPalette(t)
	panel := layout.Rect{Col: 0, Row: 0, Width: 40, Height: 8}

	var bar Bar

	menus := bar.Segments("Local", "Year", layout.CompactMinWidth, pal)
	draw := func(rows []Row, rule int) *canvas.Canvas {
		cv := canvas.New(panel.Width, panel.Height, pal.Base)
		bar.Draw(cv, &panel, menus, rows, rule, pal)

		return cv
	}

	assert.Empty(t, draw(SortRows([]string{"Year"}, pal), 0).Zones(), "no menu shows")

	bar.Open(SortPicker, 1)

	sorts := draw(SortRows([]string{"Artist", "Favorites only"}, pal), 1)
	assert.Contains(t, sorts.Plain(), "│ Favorites only │")
	assert.Contains(t, sorts.Plain(), "│────────────────│")

	tags := map[any]bool{}
	for _, zone := range sorts.Zones() {
		tags[zone.Tag] = true
	}

	assert.True(t, tags[ItemZone{Menu: SortPicker, Index: 1}])
	assert.True(t, tags[BoxZone{}])

	bar.Open(SourcePicker, 0)

	marked := pal.Style(theme.Success, theme.Surface, false)
	sources := draw([]Row{{Mark: "●", Name: "Local", Label: "8", MarkStyle: marked, NameStyle: marked, LabelStyle: marked}}, 0)
	row := strings.Split(sources.Plain(), "\n")[2]
	require.Contains(t, row, "● Local")
	assert.Contains(t, row, "8 │")
}
